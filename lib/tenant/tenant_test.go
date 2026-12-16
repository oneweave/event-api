package tenant_test

import (
	"testing"

	"github.com/oneweave/event-api/v2/lib"
	"github.com/oneweave/event-api/v2/lib/tenant"
	eventid "github.com/oneweave/event-id"
	a "github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTenantEvents_ConstructorsAndValidation(t *testing.T) {
	assert := a.New(t)

	tenantID, err := eventid.New(tenant.Prefix)
	require.NoError(t, err)
	userID, err := eventid.New("usr")
	require.NoError(t, err)

	t.Run("TenantUser validation", func(t *testing.T) {
		user := tenant.NewTenantUser()
		user.UserID = userID
		user.FirstName = "Ada"
		user.SecondName = "Lovelace"
		user.Email = "ada@oneweave.io"
		assert.NoError(lib.ValidateStruct(&user))

		user.Email = "not-an-email"
		assert.Error(lib.ValidateStruct(&user))
	})

	t.Run("TenantRegisteredCloudEvent", func(t *testing.T) {
		ev := tenant.NewTenantRegisteredCloudEvent()
		assert.Equal(tenant.TenantStatusActive, ev.Data.Status)
		assert.Equal("active", ev.Data.Status.String())

		ev.Source = "https://oneweave.io/tenant-management"
		ev.Subject = tenantID
		ev.Dataschema = "https://oneweave.io/schemas/tenant.registered.v1"
		ev.TenantID = tenantID
		ev.Data.TenantID = tenantID
		ev.Data.Name = "Acme Corp"

		assert.NoError(lib.ValidateStruct(&ev))

		ev.Data.Status = tenant.TenantStatus{Value: "unknown"}
		assert.Error(lib.ValidateStruct(&ev))
	})

	t.Run("TenantUpdatedCloudEvent", func(t *testing.T) {
		ev := tenant.NewTenantUpdatedCloudEvent()
		ev.Source = "https://oneweave.io/tenant-management"
		ev.Subject = tenantID
		ev.Dataschema = "https://oneweave.io/schemas/tenant.updated.v1"
		ev.TenantID = tenantID
		ev.Data.TenantID = tenantID
		ev.Data.Name = "Acme Corp"
		ev.Data.Status = tenant.TenantStatusRetired

		assert.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("TenantManagement liveness events", func(t *testing.T) {
		req := tenant.NewTenantManagementLivenessRequestedCloudEvent()
		req.Source = "https://oneweave.io/monitor"
		req.Subject = "tenant-management"
		req.Dataschema = "https://oneweave.io/schemas/tenant.management.liveness.requested"
		req.TenantID = tenantID
		assert.NoError(lib.ValidateStruct(&req))

		passed := tenant.NewTenantManagementLivenessPassedCloudEvent()
		passed.Source = "https://oneweave.io/tenant-management"
		passed.Subject = "tenant-management"
		passed.Dataschema = "https://oneweave.io/schemas/tenant.management.liveness.passed"
		passed.TenantID = tenantID
		assert.NoError(lib.ValidateStruct(&passed))

		failed := tenant.NewTenantManagementLivenessFailedCloudEvent("auth error")
		failed.Source = "https://oneweave.io/tenant-management"
		failed.Subject = "tenant-management"
		failed.Dataschema = "https://oneweave.io/schemas/tenant.management.liveness.failed"
		failed.TenantID = tenantID
		assert.NoError(lib.ValidateStruct(&failed))
	})
}
