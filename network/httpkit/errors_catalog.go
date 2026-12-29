package httpkit

import (
	"fmt"
	"net/http"
)

// Predefined errors. Pass one to Response.Error; use WithDetails or WithMessage to adapt a copy.
var (
	ErrBadRequest               = NewError(http.StatusBadRequest, "bad_request", "The request could not be processed")
	ErrMalformedJSON            = NewError(http.StatusBadRequest, "malformed_json", "Request body is not valid JSON")
	ErrCurrentPasswordIncorrect = NewError(http.StatusBadRequest, "current_password_incorrect", "Current password is incorrect")
	ErrResetTokenInvalid        = NewError(http.StatusBadRequest, "reset_token_invalid", "Reset link is invalid or expired")
	ErrWorkspaceNotSelected     = NewError(http.StatusBadRequest, "workspace_not_selected", "Select a workspace")

	ErrUnauthenticated    = NewError(http.StatusUnauthorized, "unauthenticated", "Authentication required")
	ErrInvalidCredentials = NewError(http.StatusUnauthorized, "invalid_credentials", "Invalid username or password")
	ErrSessionExpired     = NewError(http.StatusUnauthorized, "session_expired", "Session missing or expired")

	ErrForbidden               = NewError(http.StatusForbidden, "forbidden", "You are not allowed to do this")
	ErrOriginNotAllowed        = NewError(http.StatusForbidden, "origin_not_allowed", "Origin not allowed")
	ErrPlatformAdminRequired   = NewError(http.StatusForbidden, "platform_admin_required", "Platform administrator required")
	ErrWorkspaceAdminRequired  = NewError(http.StatusForbidden, "workspace_admin_required", "Workspace administrator required")
	ErrWorkspaceAccessRequired = NewError(http.StatusForbidden, "workspace_access_required", "Workspace access required")
	ErrLicenseManagerRequired  = NewError(http.StatusForbidden, "license_manager_required", "License manager required")
	ErrManagePeopleRequired    = NewError(http.StatusForbidden, "manage_people_required", "Manage people permission required")
	ErrAccountNotEditable      = NewError(http.StatusForbidden, "account_not_editable", "You cannot edit this account")
	ErrSystemAdminProtected    = NewError(http.StatusForbidden, "system_admin_protected", "System administrators are managed by the operator")
	ErrSystemRoleProtected     = NewError(http.StatusForbidden, "system_role_protected", "System roles are managed by the operator")
	ErrReservedPermission      = NewError(http.StatusForbidden, "reserved_permission", "Reserved permissions cannot be assigned to workspace roles")

	ErrNotFound                  = NewError(http.StatusNotFound, "not_found", "Resource not found")
	ErrRouteNotFound             = NewError(http.StatusNotFound, "route_not_found", "Resource not found")
	ErrWorkspaceNotFound         = NewError(http.StatusNotFound, "workspace_not_found", "Workspace not found")
	ErrUserNotFound              = NewError(http.StatusNotFound, "user_not_found", "User not found")
	ErrMemberNotFound            = NewError(http.StatusNotFound, "member_not_found", "Member not found")
	ErrRoleNotFound              = NewError(http.StatusNotFound, "role_not_found", "Role not found")
	ErrAssignableRoleNotFound    = NewError(http.StatusNotFound, "assignable_role_not_found", "Assignable role not found")
	ErrAttachableAccountNotFound = NewError(http.StatusNotFound, "attachable_account_not_found", "Attachable account not found")
	ErrLicenseNotFound           = NewError(http.StatusNotFound, "license_not_found", "License not found")

	ErrMethodNotAllowed = NewError(http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")

	ErrConflict                   = NewError(http.StatusConflict, "conflict", "The change conflicts with an existing record")
	ErrAccountCreationFailed      = NewError(http.StatusConflict, "account_creation_failed", "Account could not be created")
	ErrRoleNameTaken              = NewError(http.StatusConflict, "role_name_taken", "Role name already exists")
	ErrWorkspaceHasChildren       = NewError(http.StatusConflict, "workspace_has_children", "Delete this workspace's sub-workspaces first")
	ErrSeatsBelowAssigned         = NewError(http.StatusConflict, "seats_below_assigned", "Unassign users before reducing the seats")
	ErrLicenseEnded               = NewError(http.StatusConflict, "license_ended", "This license has ended; users can only be removed")
	ErrLicenseTypeImmutable       = NewError(http.StatusConflict, "license_type_immutable", "The license type cannot be changed")
	ErrGlobalLicenseNotAssignable = NewError(http.StatusConflict, "global_license_not_assignable", "Global licenses already cover every member")

	ErrPayloadTooLarge = NewError(http.StatusRequestEntityTooLarge, "payload_too_large", "Request body is too large")

	ErrUnsupportedMediaType = NewError(http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type must be application/json")

	ErrValidationFailed     = NewError(http.StatusUnprocessableEntity, "validation_failed", "Request validation failed")
	ErrInvalidLicensePeriod = NewError(http.StatusUnprocessableEntity, "invalid_license_period", "Expiry must be after activation", Detail{Field: "body.expires_at", Code: DetailOutOfRange, Message: "Must be after starts_at"})
	ErrLicenseSeatsMismatch = NewError(http.StatusUnprocessableEntity, "license_seats_mismatch", "Seats are required for user-bound licenses only", Detail{Field: "body.seats", Code: DetailInvalidChoice, Message: "Required for user, forbidden for global"})
	ErrUnknownModule        = NewError(http.StatusUnprocessableEntity, "unknown_module", "Unknown module", Detail{Field: "body.modules", Code: DetailInvalidChoice, Message: "Contains an unknown module"})
	ErrUnknownPermission    = NewError(http.StatusUnprocessableEntity, "unknown_permission", "Unknown permission", Detail{Field: "body.permissions", Code: DetailInvalidChoice, Message: "Contains an unknown permission"})

	ErrRateLimited = NewError(http.StatusTooManyRequests, "rate_limited", "Too many requests, retry later")

	ErrInternal = NewError(http.StatusInternalServerError, "internal_error", "Something went wrong")

	ErrUpstream = NewError(http.StatusBadGateway, "upstream_error", "An external service did not respond")

	ErrServiceUnavailable = NewError(http.StatusServiceUnavailable, "service_unavailable", "Service temporarily unavailable")
)

// SeatsExceeded reports that more users were assigned than the license seats.
func SeatsExceeded(seats int) *Error {
	return NewError(http.StatusConflict, "seats_exceeded", fmt.Sprintf("This license has %d seats", seats))
}
