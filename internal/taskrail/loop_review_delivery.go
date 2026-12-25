package taskrail

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
)

func (s *Service) negotiateReviewAdapter(ctx context.Context, invocation LoopInvocation, batch *ParallelBatch, stderr io.Writer) error {
	id, err := randomLoopInvocationID()
	if err != nil {
		return err
	}
	request := ReviewCapabilityRequest{SchemaVersion: 2, RequestID: id, Operation: "capabilities", Repository: s.paths.WorktreeRoot,
		TargetRef: batch.Plan.BaseRef, Timeout: stringPtr(invocation.Timeout.String())}
	receipt := &ReviewCapabilityReceipt{Request: request}
	batch.Delivery.Capability = receipt
	data, err := runReviewDocument(ctx, invocation.Timeout, *batch.Plan.ReviewAdapter, request.Repository, request, stderr)
	batch.Delivery.recordAdapterProcess(err)
	if err == nil {
		var result ReviewCapabilityResult
		err = decodeReviewDocument(data, []string{"schema_version", "request_id", "operation", "target_id", "capabilities", "message"}, nil, &result)
		if err == nil {
			receipt.Result = &result
			if result.SchemaVersion != 2 || result.RequestID != id || result.Operation != "capabilities" || result.TargetID == "" ||
				!slices.Contains(result.Capabilities, "checked_combined_ff_v1") {
				err = fmt.Errorf("adapter does not support checked_combined_ff_v1")
			}
		}
	}
	if err != nil {
		receipt.Error = stringPtr(err.Error())
	}
	return err
}

func (d *ParallelDelivery) recordAdapterProcess(err error) {
	if errors.As(err, new(uncontainedAdapterError)) {
		d.mayRemain = true
	}
}

func callCheckedReviewAdapter(ctx context.Context, invocation LoopInvocation, batch *ParallelBatch, request ReviewAdapterRequest, stderr io.Writer) (ReviewAdapterResult, error) {
	id, err := randomLoopInvocationID()
	if err != nil {
		return ReviewAdapterResult{}, err
	}
	request.RequestID = id
	receipt := ReviewOperationReceipt{Request: request, Outcome: "unknown"}
	result, err := runReviewAdapter(ctx, invocation.Timeout, *batch.Plan.ReviewAdapter, request, stderr)
	if errors.Is(err, errLoopInterrupted) {
		// The adapter never started, so there is no operation to report.
		return ReviewAdapterResult{}, err
	}
	batch.Delivery.recordAdapterProcess(err)
	receipt.Result = result
	if err != nil {
		receipt.Error = stringPtr(err.Error())
	} else {
		receipt.Outcome = result.State
		batch.Delivery.Remote = "adapter_reported"
	}
	batch.Delivery.Operations = append(batch.Delivery.Operations, receipt)
	if result == nil {
		return ReviewAdapterResult{}, err
	}
	return *result, err
}

// The adapter must implement the final compare-and-merge itself. A coordinator
// inspection alone cannot prevent hosted target or approval TOCTOU races.
func (s *Service) deliverParallelReviews(ctx context.Context, invocation LoopInvocation, snapshot LoopPreflightSnapshot, batch *ParallelBatch, sourceBefore loopCheckSnapshot, stderr io.Writer) []MachineViolation {
	defer func() {
		for _, worker := range batch.Workers {
			if !slices.Contains(batch.Delivery.PublishedTasks, worker.Task.TaskID) {
				batch.Delivery.PendingTasks = append(batch.Delivery.PendingTasks, worker.Task.TaskID)
			}
		}
	}()
	if !batch.Integration.AggregatePass || batch.Integration.Head == nil || batch.Integration.Check == nil || len(batch.Integration.AcceptedTasks) == 0 {
		batch.Delivery.Publication = "refused"
		return nil
	}
	integration, err := NewService(*batch.Integration.Workspace)
	if err != nil {
		return reviewDeliveryRefusal(batch, err)
	}
	if batch.Integration.checked == nil || batch.Integration.checked.Git.Head != *batch.Integration.Head || batch.Integration.Check.Head != *batch.Integration.Head {
		return reviewDeliveryRefusal(batch, fmt.Errorf("checked integration binding is unavailable"))
	}
	checked := *batch.Integration.checked
	request := ReviewAdapterRequest{SchemaVersion: 2, Repository: *batch.Integration.Workspace, TargetID: batch.Delivery.Capability.Result.TargetID,
		TargetRef: batch.Plan.BaseRef, SourceRef: "refs/heads/taskrail-review/" + batch.Delivery.Capability.Request.RequestID,
		ExpectedTargetHead: batch.Plan.BaseHead, CandidateHead: checked.Git.Head, Check: batch.Integration.Check,
		Timeout: stringPtr(invocation.Timeout.String())}
	for _, operation := range []string{"publish_branch", "open_change", "inspect_change", "inspect_change", "merge_change"} {
		if err := s.reviewPublicationBinding(ctx, snapshot, sourceBefore, integration, checked); err != nil {
			return reviewDeliveryRefusal(batch, err)
		}
		if batch.interrupted(ctx, "before the review adapter's "+operation, nil) {
			batch.Delivery.refuse()
			return nil
		}
		request.Operation = operation
		result, callErr := callCheckedReviewAdapter(ctx, invocation, batch, request, stderr)
		if callErr != nil || result.State != "applied" {
			// An inspection cannot change publication; a failed mutating call may
			// have applied even when its result is absent or untrustworthy.
			if operation != "inspect_change" && (callErr != nil || result.State == "unknown") && !errors.Is(callErr, errLoopInterrupted) {
				batch.Delivery.Publication = "unknown"
			}
			if callErr != nil && batch.interrupted(ctx, "during the review adapter's "+operation, callErr) {
				batch.Delivery.refuse()
				return nil
			}
			if callErr == nil {
				callErr = fmt.Errorf("adapter %s: %s: %s", operation, result.State, result.Message)
			}
			return reviewDeliveryRefusal(batch, callErr)
		}
		switch operation {
		case "open_change":
			request.ChangeID = result.ChangeID
		case "inspect_change":
			if !reviewApproved(result) || (request.ApprovalToken != nil && !equalOptionalString(request.ApprovalToken, result.ApprovalToken)) {
				return reviewDeliveryRefusal(batch, fmt.Errorf("adapter approval/check is pending, refused, or changed"))
			}
			request.ApprovalToken = result.ApprovalToken
		case "merge_change":
			batch.Delivery.Publication = "applied"
			batch.Delivery.HeadAfter = result.MergeHead
			batch.Delivery.PublishedTasks = append(batch.Delivery.PublishedTasks, batch.Integration.AcceptedTasks...)
		}
		if err := s.reviewPublicationBinding(ctx, snapshot, sourceBefore, integration, checked); err != nil {
			return reviewDeliveryRefusal(batch, err)
		}
	}
	return nil
}

// loopParallelFinishReview reports the source after review delivery and downgrades
// the outcome when any mutation violation was observed.
func (s *Service) loopParallelFinishReview(ctx context.Context, snapshot LoopPreflightSnapshot, diagnostic *LoopDiagnostic, batch *ParallelBatch) {
	reported := len(diagnostic.MutationViolations)
	s.reportParallelSource(ctx, snapshot, diagnostic)
	parallelOutcome(diagnostic, batch)
	if len(diagnostic.MutationViolations) != 0 {
		batch.Delivery.failed = true
		if len(batch.Delivery.PublishedTasks) == 0 {
			diagnostic.Outcome = "batch_failed"
		} else {
			diagnostic.Outcome = "batch_partial"
		}
		// Without a passing aggregate nothing was sent for publication, so there
		// is no remote state to reconcile unless the source drifted or could not be read.
		if !batch.Integration.AggregatePass && len(diagnostic.MutationViolations) == reported {
			return
		}
		diagnostic.NextAction = "Preserve receipts and inspect/reconcile adapter outcomes and source drift before another invocation; do not retry uncertain operations."
	}
	if len(batch.Delivery.PublishedTasks) != 0 {
		diagnostic.NextAction += " Bring the merge into the local branch before another loop invocation, which would otherwise run the merged tasks again."
	}
}

// refuse records a stop before merge_change, unless an operation whose effect
// is unknown came first.
func (d *ParallelDelivery) refuse() {
	if d.Publication == "not_attempted" {
		d.Publication = "refused"
	}
}

func reviewDeliveryRefusal(batch *ParallelBatch, err error) []MachineViolation {
	batch.Delivery.refuse()
	return []MachineViolation{parallelViolation("adapter_failed", err.Error())}
}

func (s *Service) reviewPublicationBinding(ctx context.Context, snapshot LoopPreflightSnapshot, sourceBefore loopCheckSnapshot, integration *Service, checked loopCheckSnapshot) error {
	sourceAfter, err := rereadInterrupted(ctx, s.loopCheckSnapshot)
	if err != nil {
		return fmt.Errorf("could not read the source repository before/during review publication: %w", err)
	}
	if !reflect.DeepEqual(sourceBefore, sourceAfter) {
		return errors.New("source repository changed before/during review publication")
	}
	if !reflect.DeepEqual(sourceAfter.Inputs, snapshot.Inputs()) || !reflect.DeepEqual(sourceAfter.Git, snapshot.Git()) ||
		!reflect.DeepEqual(sourceAfter.RootRefs, snapshot.RootRefs()) || !reflect.DeepEqual(sourceAfter.GitConfig, snapshot.GitConfig()) {
		return fmt.Errorf("source repository no longer matches frozen preflight")
	}
	if integration != nil {
		after, err := rereadInterrupted(ctx, integration.loopCheckSnapshot)
		if err != nil {
			return fmt.Errorf("could not read the checked integration repository before/during review publication: %w", err)
		}
		if !reflect.DeepEqual(checked, after) {
			return errors.New("checked integration repository changed before/during review publication")
		}
	}
	check, err := resolveLoopCheck(LoopInvocation{Check: snapshot.check.Path})
	if err != nil || !reflect.DeepEqual(check, snapshot.check) {
		return fmt.Errorf("check executable changed before/during review publication: %v", err)
	}
	return nil
}
