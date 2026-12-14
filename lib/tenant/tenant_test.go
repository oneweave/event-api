package tenant

import (
	"testing"

	eventid "github.com/oneweave/event-id"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/oneweave/event-api/lib"
)

func newValidEnvelope(t *testing.T) lib.Envelope {
	t.Helper()
	subjectID, err := eventid.New(Prefix)
	require.NoError(t, err)
	corrID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)
	causID, err := eventid.New(lib.Prefix)
	require.NoError(t, err)

	env := lib.NewEnvelope()
	env.Source = "/oneweave/tenant-management"
	env.Subject = subjectID
	env.CorrelationID = corrID
	env.CausationID = causID
	return env
}

func TestTenantEventsValidation(t *testing.T) {
	tests := []struct {
		name      string
		buildEvt  func(t *testing.T) any
		expectErr bool
	}{
		{
			name: "valid tenant registered event",
			buildEvt: func(t *testing.T) any {
				evt := NewTenantRegisteredCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				tenantID, err := eventid.New(Prefix)
				require.NoError(t, err)
				evt.Data.TenantID = tenantID
				evt.Data.Name = "Acme Corp"
				assert.Equal(t, TenantStatusActive, evt.Data.Status)
				assert.Equal(t, "active", evt.Data.Status.String())
				return &evt
			},
			expectErr: false,
		},
		{
			name: "valid tenant updated event with retired status",
			buildEvt: func(t *testing.T) any {
				evt := NewTenantUpdatedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				tenantID, err := eventid.New(Prefix)
				require.NoError(t, err)
				evt.Data.TenantID = tenantID
				evt.Data.Name = "Acme Corp"
				evt.Data.Status = TenantStatusRetired
				return &evt
			},
			expectErr: false,
		},
		{
			name: "rejects invalid tenant status",
			buildEvt: func(t *testing.T) any {
				evt := NewTenantUpdatedCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				tenantID, err := eventid.New(Prefix)
				require.NoError(t, err)
				evt.Data.TenantID = tenantID
				evt.Data.Name = "Acme Corp"
				evt.Data.Status = TenantStatus{Value: "suspended"}
				return &evt
			},
			expectErr: true,
		},
		{
			name: "rejects invalid tenantId",
			buildEvt: func(t *testing.T) any {
				evt := NewTenantRegisteredCloudEvent()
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
				evt := NewTenantRegisteredCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				tenantID, err := eventid.New(Prefix)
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
				evt := NewTenantRegisteredCloudEvent()
				evt.Envelope = newValidEnvelope(t)
				evt.Type = "tenant.wrong.v1"
				tenantID, err := eventid.New(Prefix)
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
	userID, err := eventid.New("usr")
	require.NoError(t, err)

	tests := []struct {
		name      string
		user      TenantUser
		expectErr bool
	}{
		{
			name: "valid user",
			user: TenantUser{
				UserID:     userID,
				FirstName:  "Ada",
				SecondName: "Lovelace",
				Email:      "ada@example.com",
			},
			expectErr: false,
		},
		{
			name: "invalid email",
			user: TenantUser{
				UserID:     userID,
				FirstName:  "Ada",
				SecondName: "Lovelace",
				Email:      "not-an-email",
			},
			expectErr: true,
		},
		{
			name: "invalid userId",
			user: TenantUser{
				UserID:     "invalid",
				FirstName:  "Ada",
				SecondName: "Lovelace",
				Email:      "ada@example.com",
			},
			expectErr: true,
		},
		{
			name:      "empty user from constructor fails validation",
			user:      NewTenantUser(),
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
	t.Run("liveness requested valid", func(t *testing.T) {
		evt := NewTenantManagementLivenessRequestedCloudEvent()
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, TenantManagementLivenessRequestedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))
	})

	t.Run("liveness passed valid and rejects wrong status", func(t *testing.T) {
		evt := NewTenantManagementLivenessPassedCloudEvent()
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, TenantManagementLivenessPassedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))

		evt.Data.Status = "unhealthy"
		assert.Error(t, lib.ValidateStruct(&evt))
	})

	t.Run("liveness failed valid and rejects empty error", func(t *testing.T) {
		evt := NewTenantManagementLivenessFailedCloudEvent("identity provider error")
		evt.Envelope = newValidEnvelope(t)
		assert.Equal(t, TenantManagementLivenessFailedType, evt.Type)
		assert.NoError(t, lib.ValidateStruct(&evt))

		evt.Data.Error = ""
		assert.Error(t, lib.ValidateStruct(&evt))
	})
}
