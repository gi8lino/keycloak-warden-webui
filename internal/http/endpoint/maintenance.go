package endpoint

import (
	"net/http"
)

// maintenanceNotice returns the success message for a completed maintenance operation.
func maintenanceNotice(operation string) string {
	switch operation {
	case "prune":
		return "Database cleanup completed."
	case "optimize":
		return "Database optimization completed."
	default:
		return ""
	}
}

// RunMaintenance triggers one of Warden's two supported housekeeping operations.
func RunMaintenance(api maintenanceWriter, pages *Pages) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		operation := r.PathValue("operation")

		var action administrativeAction
		var run func() error

		switch operation {
		case "prune":
			action = actionPrune
			run = func() error {
				_, err := api.PruneObservations(r.Context())
				return err
			}
		case "optimize":
			action = actionOptimize
			run = func() error {
				_, err := api.OptimizeDatabase(r.Context())
				return err
			}
		default:
			NotFound(pages)(w, r)
			return
		}

		err := pages.auditAction(r, action, run)
		if err != nil {
			pages.fail(r, w, currentUser(r), err)
			return
		}

		pages.redirect(w, r, "/system/maintenance?done="+operation)
	}
}
