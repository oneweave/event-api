package tenant_test

import (
	"testing"

	"github.com/oneweave/event-api/lib"
	"github.com/oneweave/event-api/lib/tenant"
	eventid "github.com/oneweave/event-id"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newValidEnvelope(t *testing.T) lib.Envelope {
	t.Helper()
	subjectID, err := eventid.New(tenant.Prefix)
	require.NoError(t, err)
	corrID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)
	causID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)

	env := lib.NewEnvelope()
	env.Source = "https://oneweave.io/tenant-management"
	env.Subject = subjectID
	env.Dataschema = "https://oneweave.io/schemas/tenant.v1"
	env.CorrelationID = corrID
	env.CausationID = causID
	return env
}

func TestTenantEvents_ConstructorsAndValidation(t *testing.T) {
	a := assert.New(t)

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
		a.NoError(lib.ValidateStruct(&user))

		user.Email = "not-an-email"
		a.Error(lib.ValidateStruct(&user))
	})

	t.Run("TenantRegisteredCloudEvent", func(t *testing.T) {
		ev := tenant.NewTenantRegisteredCloudEvent()
		a.Equal(tenant.TenantStatusActive, ev.Data.Status)
		a.Equal("active", ev.Data.Status.String())

		ev.Source = "https://oneweave.io/tenant-management"
		ev.Subject = tenantID
		ev.Dataschema = "https://oneweave.io/schemas/tenant.registered.v1"
		ev.Data.TenantID = tenantID
		ev.Data.Name = "Acme Corp"

		a.NoError(lib.ValidateStruct(&ev))

		ev.Data.Status = tenant.TenantStatus{Value: "unknown"}
		a.Error(lib.ValidateStruct(&ev))
	})

	t.Run("TenantUpdatedCloudEvent", func(t *testing.T) {
		ev := tenant.NewTenantUpdatedCloudEvent()
		ev.Source = "https://oneweave.io/tenant-management"
		ev.Subject = tenantID
		ev.Dataschema = "https://oneweave.io/schemas/tenant.updated.v1"
		ev.Data.TenantID = tenantID
		ev.Data.Name = "Acme Corp"
		ev.Data.Status = tenant.TenantStatusRetired

		a.NoError(lib.ValidateStruct(&ev))
	})

	t.Run("TenantManagement liveness events", func(t *testing.T) {
		req := tenant.NewTenantManagementLivenessRequestedCloudEvent()
		req.Source = "https://oneweave.io/monitor"
		req.Subject = "tenant-management"
		req.Dataschema = "https://oneweave.io/schemas/tenant.management.liveness.requested"
		a.NoError(lib.ValidateStruct(&req))

		passed := tenant.NewTenantManagementLivenessPassedCloudEvent()
		passed.Source = "https://oneweave.io/tenant-management"
		passed.Subject = "tenant-management"
		passed.Dataschema = "https://oneweave.io/schemas/tenant.management.liveness.passed"
		a.NoError(lib.ValidateStruct(&passed))

		failed := tenant.NewTenantManagementLivenessFailedCloudEvent("auth error")
		failed.Source = "https://oneweave.io/tenant-management"
		failed.Subject = "tenant-management"
		failed.Dataschema = "https://oneweave.io/schemas/tenant.management.liveness.failed"
		a.NoError(lib.ValidateStruct(&failed))
	})
}

func TestTenantEventsValidation(t *testing.T) {
	tests := []struct {
		name      string
		buildEvt  func(t *testing.T) any
		expectErr bool
	}{
		{
			name: "rejects invalid tenantId",
			buildEvt: func(t *testing.T) any {
				evt := tenant.NewTenantRegisteredCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Data.TenantID = "bad-id"
				evt.Data.Name = "Acme Corp"
				return &evt
			},
			expectErr: true,
		},
		{
			name: "rejects empty tenant name",
			buildEvt: func(t *testing.T) any {
				evt := tenant.NewTenantRegisteredCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				tenantID, err := eventid.New(tenant.Prefix)
				require.NoError(t, err)
				evt.Data.TenantID = tenantID
				evt.Data.Name = ""
				return &evt
			},
			expectErr: true,
		},
		{
			name: "rejects wrong event type",
			buildEvt: func(t *testing.T) any {
				evt := tenant.NewTenantRegisteredCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Type = "tenant.wrong.v1"
				tenantID, err := eventid.New(tenant.Prefix)
				require.NoError(t, err)
				evt.Data.TenantID = tenantID
				evt.Data.Name = "Acme Corp"
				return &evt
			},
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := lib.ValidateStruct(tt.buildEvt(t))
			if tt.expectErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestTenantUserValidation(t *testing.T) {
	tests := []struct {
		name      string
		user      tenant.TenantUser
		expectErr bool
	}{
		{
			name: "invalid userId",
			user: tenant.TenantUser{
				UserID:     "invalid",
				FirstName:  "Ada",
				SecondName: "Lovelace",
				Email:      "ada@example.com",
			},
			expectErr: true,
		},
		{
			name:      "empty user from constructor fails validation",
			user:      tenant.NewTenantUser(),
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := lib.ValidateStruct(&tt.user)
			if tt.expectErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestTenantManagementLivenessEvents(t *testing.T) {
	t.Run("liveness passed rejects wrong status", func(t *testing.T) {
		evt := tenant.NewTenantManagementLivenessPassedCloudEvent()
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, tenant.TenantManagementLivenessPassedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))

		evt.Data.Status = "unhealthy"
		assert.Error(t, lib.ValidateStruct(&evt))
	})

	t.Run("liveness failed rejects empty error", func(t *testing.T) {
		evt := tenant.NewTenantManagementLivenessFailedCloudEvent("identity provider error")
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, tenant.TenantManagementLivenessFailedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))

		evt.Data.Error = ""
		assert.Error(t, lib.ValidateStruct(&evt))
	})
}
