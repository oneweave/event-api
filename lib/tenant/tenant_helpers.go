package tenant

var (
	// TenantStatusActive indicates the tenant is live and operational.
	TenantStatusActive = TenantStatus{Value: "active"}
	// TenantStatusRetired indicates the tenant has been retired.
	TenantStatusRetired = TenantStatus{Value: "retired"}
)

// String returns the string representation of TenantStatus.
func (s TenantStatus) String() string {
	return s.Value
}
