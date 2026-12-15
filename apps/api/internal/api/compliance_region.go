package api

import (
	"net/http"
	"strings"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/middleware"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/api/responses"
	orgapplication "github.com/VinnsEdesigner/vyzorix/apps/api/internal/application/organization"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
	"github.com/VinnsEdesigner/vyzorix/apps/api/openapi"
	"github.com/gin-gonic/gin"
)

// complianceRegionGuard enforces the organisation's regional restrictions:
// a declared data residency must match the deployment's region, and a country
// allow-list (when the edge supplies the caller's country) must contain it. It
// fails open on a policy read error: a geo gate must not take the console down
// with a policy outage.
func (s *Server) complianceRegionGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		// A deployment-level allow-list applies to every request, whatever the
		// organisation has configured.
		if !s.deploymentCountryPermitted(c) {
			responses.RespondStructured(c, http.StatusUnavailableForLegalReasons,
				"this region is not permitted for this deployment")
			c.Abort()

			return
		}

		orgID := middleware.GetOrganizationID(c)
		if orgID == "" || s.policyService == nil {
			c.Next()

			return
		}

		// The policy endpoint must stay reachable while a restriction is in force:
		// otherwise a mismatched declaration locks the organisation out of the one
		// call that can correct it.
		if strings.HasSuffix(c.FullPath(), "/policy") {
			c.Next()

			return
		}
		resolved, err := s.policyService.Effective(c.Request.Context(), orgID)
		if err != nil {
			c.Next()

			return
		}

		if declared, ok := orgapplication.PolicyString(resolved, policy.KeyDataResidencyRegion); ok && declared != "" {
			if region := strings.TrimSpace(s.config.DeploymentRegion); region != "" && !strings.EqualFold(region, declared) {
				responses.RespondStructured(c, http.StatusUnavailableForLegalReasons,
					"this organisation's data must reside in "+declared+"; this deployment serves "+region)
				c.Abort()

				return
			}
		}

		if allowed, ok := orgapplication.PolicyStringList(resolved, policy.KeyComplianceAllowedCountries); ok && len(allowed) > 0 {
			country := strings.ToUpper(strings.TrimSpace(c.GetHeader(s.complianceCountryHeader())))
			if country != "" {
				permitted := false
				for _, code := range allowed {
					if strings.EqualFold(strings.TrimSpace(code), country) {
						permitted = true
						break
					}
				}
				if !permitted {
					responses.RespondStructured(c, http.StatusUnavailableForLegalReasons,
						"this region is not permitted for the organisation")
					c.Abort()

					return
				}
			}
		}

		c.Next()
	}
}

// deploymentCountryPermitted reports whether the caller's country is allowed by
// the deployment's own allow-list. No header means no geo signal, so the request
// proceeds.
func (s *Server) deploymentCountryPermitted(c *gin.Context) bool {
	allowed := s.config.DeploymentAllowedCountries
	if len(allowed) == 0 {
		return true
	}
	country := strings.ToUpper(strings.TrimSpace(c.GetHeader(s.complianceCountryHeader())))
	if country == "" {
		return true
	}
	for _, code := range allowed {
		if strings.EqualFold(strings.TrimSpace(code), country) {
			return true
		}
	}

	return false
}

// compliancePosture handles GET /v1/compliance/posture. It is public: the landing
// site's compliance notice has no session, and the answer carries no tenant data.
// @Summary      Compliance posture
// @Description  Returns the deployment's region, whether access is restricted and whether the caller's country is permitted. Public and tenant-free.
// @Tags         settings
// @Produce      json
// @Success      200  {object}  openapi.CompliancePosture  "posture"
// @Router       /compliance/posture [get]
func (s *Server) compliancePosture(c *gin.Context) {
	region := strings.TrimSpace(s.config.DeploymentRegion)
	allowed := s.config.DeploymentAllowedCountries
	callerCountry := strings.ToUpper(strings.TrimSpace(c.GetHeader(s.complianceCountryHeader())))

	c.JSON(http.StatusOK, openapi.CompliancePosture{
		Region:           region,
		Restricted:       len(allowed) > 0,
		AllowedCountries: append([]string{}, allowed...),
		CallerCountry:    callerCountry,
		Permitted:        s.deploymentCountryPermitted(c),
	})
}

func (s *Server) complianceCountryHeader() string {
	if strings.TrimSpace(s.config.ComplianceCountryHeader) != "" {
		return s.config.ComplianceCountryHeader
	}

	return "CF-IPCountry"
}

// deploymentRegion handles GET /v1/compliance/region.
// @Summary      Deployment region
// @Description  Returns the region this deployment declares, so a client can show where the data is served from.
// @Tags         settings
// @Produce      json
// @Success      200  {object}  openapi.DeploymentRegionResult  "region"
// @Router       /compliance/region [get]
func (s *Server) deploymentRegion(c *gin.Context) {
	c.JSON(http.StatusOK, openapi.DeploymentRegionResult{Region: strings.TrimSpace(s.config.DeploymentRegion)})
}
