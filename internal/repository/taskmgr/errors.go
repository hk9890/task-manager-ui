package taskmgr

import (
	"errors"
	"fmt"

	"github.com/hk9890/task-manager/sdk/tasks"

	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
)

// repoError wraps an SDK error. domain.RepositoryError prints its message and
// not its cause, so the mappers below give a typed SDK error the text of the
// error they received as the message, not its bare Message field: the field,
// the byte position and what the SDK wrapped it in must be in the message to
// reach the toast and the log.
func repoError(code domain.ErrorCode, op, message string, cause error) domain.RepositoryError {
	return domain.RepositoryError{Code: code, Operation: op, Message: message, Cause: cause}
}

// hookDeniedMessage names a refused write with the hook's reason first. A toast
// is one line cut to the terminal width, and the SDK's own text puts the event,
// the issue and the hook id before the reason: at 80 columns the reason was cut.
func hookDeniedMessage(denied *tasks.HookDeniedError) string {
	return fmt.Sprintf("%s: %s denied for %s by hook %q", denied.Reason, denied.Event, denied.IssueID, denied.Hook)
}

// mapIssueErr normalizes errors from the single-issue Issue() read. An unknown
// ID becomes repository.ErrIssueNotFound, the sentinel every backend returns
// from Issue. Other errors fall through to mapReadErr.
func mapIssueErr(op string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, tasks.ErrNotFound) {
		return repository.ErrIssueNotFound
	}
	return mapReadErr(op, err)
}

// mapReadErr normalizes errors from non-ID reads (Dashboard, Search, Catalogs,
// HealthCheck). "Not found" is not a meaningful outcome for these, so it is not
// special-cased here.
func mapReadErr(op string, err error) error {
	if err == nil {
		return nil
	}
	var ve *tasks.ValidationError
	var pe *tasks.ParseError
	switch {
	case errors.Is(err, tasks.ErrNoStore):
		return repoError(domain.ErrorCodeNoDatabaseFound, op, "", err)
	case errors.As(err, &ve), errors.As(err, &pe):
		return repoError(domain.ErrorCodeValidationFailed, op, err.Error(), err)
	default:
		return repoError(domain.ErrorCodeUnknown, op, "", err)
	}
}

// mapWriteErr normalizes errors from write methods. To match the documented
// Repository interface behavior (and the parity contract), an unknown ID becomes
// a domain.RepositoryError (returned by value, so errors.As matches) with
// domain.ErrorCodeCommandFailed rather than the ErrIssueNotFound sentinel. An
// in-place edit of a closed issue (tasks.ErrImmutable) becomes
// domain.ErrorCodeConflict, which the memory backend returns too.
// A write a lifecycle hook refuses becomes domain.ErrorCodeHookDenied, which is
// taskmgr-only: a policy said no, which is not a fault in the app and must not
// reach the operator as "unknown". A write that gave up on the write lock
// another writer held (tasks.ErrStoreBusy) becomes domain.ErrorCodeTimeout:
// nothing was written, and the operator can try again. A write that waited for
// the lock while the store was moved (tasks.ErrStoreMoved) becomes
// domain.ErrorCodeNoDatabaseFound: nothing was written, and trying again fails
// until the store is opened again.
func mapWriteErr(op string, err error) error {
	if err == nil {
		return nil
	}
	var ve *tasks.ValidationError
	var hde *tasks.HookDeniedError
	switch {
	case errors.Is(err, tasks.ErrNotFound):
		return repoError(domain.ErrorCodeCommandFailed, op, "issue not found", err)
	case errors.As(err, &ve):
		return repoError(domain.ErrorCodeValidationFailed, op, err.Error(), err)
	case errors.As(err, &hde):
		return repoError(domain.ErrorCodeHookDenied, op, hookDeniedMessage(hde), err)
	case errors.Is(err, tasks.ErrImmutable):
		return repoError(domain.ErrorCodeConflict, op, "issue is closed; reopen it before editing", err)
	case errors.Is(err, tasks.ErrStoreBusy):
		return repoError(domain.ErrorCodeTimeout, op, "store busy: another write holds the lock; try again", err)
	case errors.Is(err, tasks.ErrStoreMoved):
		return repoError(domain.ErrorCodeNoDatabaseFound, op, "store was moved; open it again", err)
	case errors.Is(err, tasks.ErrNoStore):
		return repoError(domain.ErrorCodeNoDatabaseFound, op, "", err)
	default:
		return repoError(domain.ErrorCodeUnknown, op, "", err)
	}
}
