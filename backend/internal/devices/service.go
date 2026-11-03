package devices

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"

	"github.com/remotex/remotex/backend/internal/audit"
	"github.com/remotex/remotex/backend/internal/httpx"
)

type Service struct {
	repo  *Repo
	audit *audit.Logger
}

func NewService(repo *Repo, audit *audit.Logger) *Service {
	return &Service{repo: repo, audit: audit}
}

// generateDeviceCode creates an unguessable RX-XXXXXX code.
func (s *Service) generateDeviceCode(ctx context.Context) (string, error) {
	for i := 0; i < 10; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(900000))
		if err != nil {
			return "", err
		}
		code := fmt.Sprintf("RX-%06d", n.Int64()+100000)

		exists, err := s.repo.CheckCodeExists(ctx, code)
		if err != nil {
			return "", err
		}
		if !exists {
			return code, nil
		}
	}
	return "", fmt.Errorf("failed to generate unique device code after 10 attempts")
}

type EnrollInput struct {
	OrgID           string
	DeviceName      string
	Platform        string
	PlatformVersion string
	AgentVersion    string
	PublicKey       string
	KeyAlgorithm    string
	IP              string
}

func (s *Service) Enroll(ctx context.Context, actorUserID string, in EnrollInput) (*Device, error) {
	if in.DeviceName == "" || in.PublicKey == "" || in.Platform == "" {
		return nil, httpx.ErrValidation
	}

	code, err := s.generateDeviceCode(ctx)
	if err != nil {
		return nil, err
	}

	device, err := s.repo.Create(ctx, in.OrgID, code, in.DeviceName, in.Platform, in.PlatformVersion, in.AgentVersion)
	if err != nil {
		return nil, err
	}

	if err := s.repo.AddKey(ctx, device.ID, in.PublicKey, in.KeyAlgorithm); err != nil {
		return nil, err
	}

	s.audit.Record(ctx, audit.Event{
		OrganizationID: in.OrgID,
		ActorUserID:    actorUserID,
		Action:         "device.enroll",
		ResourceType:   "device",
		ResourceID:     device.ID,
		IPAddress:      in.IP,
		Metadata:       map[string]interface{}{"device_code": device.DeviceCode},
	})

	return device, nil
}

func (s *Service) List(ctx context.Context, orgID string) ([]*Device, error) {
	return s.repo.ListByOrg(ctx, orgID)
}

func (s *Service) Heartbeat(ctx context.Context, deviceID string) error {
	return s.repo.Heartbeat(ctx, deviceID)
}

func (s *Service) Revoke(ctx context.Context, actorUserID, orgID, deviceID, ip string) error {
	if err := s.repo.Revoke(ctx, deviceID); err != nil {
		return err
	}
	s.audit.Record(ctx, audit.Event{
		OrganizationID: orgID,
		ActorUserID:    actorUserID,
		Action:         "device.revoke",
		ResourceType:   "device",
		ResourceID:     deviceID,
		IPAddress:      ip,
	})
	return nil
}
