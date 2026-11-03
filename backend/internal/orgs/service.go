package orgs

import (
	"context"
	"regexp"
	"strings"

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

var slugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func Slugify(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		s = "org"
	}
	if len(s) > 40 {
		s = s[:40]
	}
	return s
}

func (s *Service) Create(ctx context.Context, actorUserID, name, slug, ip string) (*Organization, error) {
	if strings.TrimSpace(name) == "" || len(name) > 120 {
		return nil, httpx.ErrValidation
	}
	if slug == "" {
		slug = Slugify(name)
	}
	if !slugRe.MatchString(slug) {
		return nil, httpx.ErrValidation
	}
	org, err := s.repo.Create(ctx, name, slug)
	if err != nil {
		return nil, err
	}
	adminRole, err := s.repo.RoleIDByName(ctx, "organization_admin")
	if err != nil {
		return nil, err
	}
	if err := s.repo.AddMember(ctx, org.ID, actorUserID, adminRole); err != nil {
		return nil, err
	}
	s.audit.Record(ctx, audit.Event{
		OrganizationID: org.ID,
		ActorUserID:    actorUserID,
		Action:         "organization.create",
		ResourceType:   "organization",
		ResourceID:     org.ID,
		IPAddress:      ip,
	})
	return org, nil
}

func (s *Service) List(ctx context.Context, userID string) ([]*Organization, error) {
	return s.repo.ListForUser(ctx, userID)
}

func (s *Service) Get(ctx context.Context, actorUserID, orgID string) (*Organization, error) {
	if _, err := s.authorize(ctx, actorUserID, orgID, []string{"super_admin", "organization_admin", "support_operator", "viewer", "device_owner"}); err != nil {
		return nil, err
	}
	return s.repo.ByID(ctx, orgID)
}

func (s *Service) UpdateName(ctx context.Context, actorUserID, orgID, name, ip string) (*Organization, error) {
	if strings.TrimSpace(name) == "" || len(name) > 120 {
		return nil, httpx.ErrValidation
	}
	if _, err := s.authorize(ctx, actorUserID, orgID, []string{"super_admin", "organization_admin"}); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateName(ctx, orgID, name); err != nil {
		return nil, err
	}
	s.audit.Record(ctx, audit.Event{
		OrganizationID: orgID,
		ActorUserID:    actorUserID,
		Action:         "organization.update",
		ResourceType:   "organization",
		ResourceID:     orgID,
		IPAddress:      ip,
	})
	return s.repo.ByID(ctx, orgID)
}

func (s *Service) Delete(ctx context.Context, actorUserID, orgID, ip string) error {
	if _, err := s.authorize(ctx, actorUserID, orgID, []string{"super_admin", "organization_admin"}); err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, orgID); err != nil {
		return err
	}
	s.audit.Record(ctx, audit.Event{
		OrganizationID: orgID,
		ActorUserID:    actorUserID,
		Action:         "organization.delete",
		ResourceType:   "organization",
		ResourceID:     orgID,
		IPAddress:      ip,
	})
	return nil
}

func (s *Service) Members(ctx context.Context, actorUserID, orgID string) ([]*Member, error) {
	if _, err := s.authorize(ctx, actorUserID, orgID, []string{"super_admin", "organization_admin", "support_operator", "viewer", "device_owner"}); err != nil {
		return nil, err
	}
	return s.repo.Members(ctx, orgID)
}

func (s *Service) AddMember(ctx context.Context, actorUserID, orgID, targetUserID, roleName, ip string) error {
	if _, err := s.authorize(ctx, actorUserID, orgID, []string{"super_admin", "organization_admin"}); err != nil {
		return err
	}
	if roleName == "" {
		roleName = "support_operator"
	}
	roleID, err := s.repo.RoleIDByName(ctx, roleName)
	if err != nil {
		return httpx.ErrValidation
	}
	if err := s.repo.AddMember(ctx, orgID, targetUserID, roleID); err != nil {
		return err
	}
	s.audit.Record(ctx, audit.Event{
		OrganizationID: orgID,
		ActorUserID:    actorUserID,
		Action:         "organization.member.add",
		ResourceType:   "user",
		ResourceID:     targetUserID,
		Metadata:       map[string]interface{}{"role": roleName},
		IPAddress:      ip,
	})
	return nil
}

func (s *Service) RemoveMember(ctx context.Context, actorUserID, orgID, targetUserID, ip string) error {
	if _, err := s.authorize(ctx, actorUserID, orgID, []string{"super_admin", "organization_admin"}); err != nil {
		return err
	}
	if err := s.repo.RemoveMember(ctx, orgID, targetUserID); err != nil {
		return err
	}
	s.audit.Record(ctx, audit.Event{
		OrganizationID: orgID,
		ActorUserID:    actorUserID,
		Action:         "organization.member.remove",
		ResourceType:   "user",
		ResourceID:     targetUserID,
		IPAddress:      ip,
	})
	return nil
}

// authorize returns the caller's role and only succeeds if it is in `allowed`.
func (s *Service) authorize(ctx context.Context, userID, orgID string, allowed []string) (string, error) {
	role, err := s.repo.MemberRole(ctx, orgID, userID)
	if err != nil {
		return "", err
	}
	for _, r := range allowed {
		if r == role {
			return role, nil
		}
	}
	return "", httpx.ErrForbidden
}
