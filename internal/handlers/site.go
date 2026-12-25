package handlers

import (
	"context"

	"github.com/swayyaam/OSCTF/internal/apigen"
	"github.com/swayyaam/OSCTF/internal/apperr"
	"github.com/swayyaam/OSCTF/internal/site"
)

// GetSite returns the public site settings.
func (s *Server) GetSite(ctx context.Context, _ apigen.GetSiteRequestObject) (apigen.GetSiteResponseObject, error) {
	if s.d.Site == nil {
		return nil, ErrNotImplemented
	}
	set, err := s.d.Site.Get(ctx)
	if err != nil {
		return nil, err
	}
	return apigen.GetSite200JSONResponse(toSite(set)), nil
}

// AdminUpdateSite applies a partial site-settings update.
func (s *Server) AdminUpdateSite(ctx context.Context, request apigen.AdminUpdateSiteRequestObject) (apigen.AdminUpdateSiteResponseObject, error) {
	actor, err := s.requireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	if s.d.Site == nil {
		return nil, ErrNotImplemented
	}
	b := request.Body
	if b == nil {
		return nil, apperr.ErrBadRequest
	}
	set, err := s.d.Site.Update(ctx, site.UpdateInput{
		Name: b.Name, Logo: b.Logo, AccentColor: b.AccentColor, DefaultTheme: (*string)(b.DefaultTheme),
		HomeContent: b.HomeContent, FooterText: b.FooterText,
		RegistrationOpen: b.RegistrationOpen, TeamMaxSize: b.TeamMaxSize,
	})
	if err != nil {
		return nil, err
	}
	s.d.Audit.Log(ctx, actor.ID, "site.update", "site", "site", nil)
	return apigen.AdminUpdateSite200JSONResponse(toSite(set)), nil
}

func toSite(s site.Settings) apigen.Site {
	return apigen.Site{
		Name: s.Name, Logo: s.Logo, AccentColor: s.AccentColor, DefaultTheme: apigen.SiteTheme(s.DefaultTheme),
		HomeContent: s.HomeContent, FooterText: s.FooterText,
		RegistrationOpen: s.RegistrationOpen, TeamMaxSize: s.TeamMaxSize,
	}
}
