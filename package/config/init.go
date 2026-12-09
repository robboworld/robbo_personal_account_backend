package config

import (
	"os"
	"strings"

	"github.com/spf13/viper"
)

func Init() error {
	viper.SetConfigName("config")
	viper.SetConfigType("yml")
	viper.AddConfigPath("./package/config")

	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viper.AutomaticEnv()
	if os.Getenv("POSTGRES_HOST") != "" {
		viper.Set("postgres.postgresDsn", "host="+os.Getenv("POSTGRES_HOST")+" port=5432 user="+os.Getenv("POSTGRES_USER")+" password="+os.Getenv("POSTGRES_PASSWORD")+" dbname="+os.Getenv("POSTGRES_DB")+" sslmode=disable")
	}
	if os.Getenv("PROJECTS_POSTGRES_DSN") != "" {
		viper.Set("projectsPostgres.postgresDsn", os.Getenv("PROJECTS_POSTGRES_DSN"))
	}
	if os.Getenv("LICENSING_POSTGRES_DSN") != "" {
		viper.Set("licensingPostgres.postgresDsn", os.Getenv("LICENSING_POSTGRES_DSN"))
	}
	if os.Getenv("LICENSING_PRIVATE_KEY_PATH") != "" {
		viper.Set("licensing.privateKeyPath", os.Getenv("LICENSING_PRIVATE_KEY_PATH"))
	}
	if os.Getenv("LICENSING_JWT_KID") != "" {
		viper.Set("licensing.jwtKid", os.Getenv("LICENSING_JWT_KID"))
	}
	if os.Getenv("LICENSING_ADDON_STATIC_DIR") != "" {
		viper.Set("licensing.addonStaticDir", os.Getenv("LICENSING_ADDON_STATIC_DIR"))
	}
	if os.Getenv("LMS_MYSQL_DSN") != "" {
		viper.Set("lmsMysql.dsn", os.Getenv("LMS_MYSQL_DSN"))
	}
	if os.Getenv("LMS_MYSQL_WRITE_DSN") != "" {
		viper.Set("lmsMysql.writeDsn", os.Getenv("LMS_MYSQL_WRITE_DSN"))
	}
	if os.Getenv("LMS_MYSQL_TLS_CA") != "" {
		viper.Set("lmsMysql.tlsCa", os.Getenv("LMS_MYSQL_TLS_CA"))
	}
	if os.Getenv("AUTH_MODE") != "" {
		viper.Set("auth.mode", os.Getenv("AUTH_MODE"))
	}
	if os.Getenv("AUTH_LMS_PASSWORD_FALLBACK") == "true" {
		viper.Set("auth.lmsPasswordFallback", true)
	} else if os.Getenv("AUTH_LMS_PASSWORD_FALLBACK") == "false" {
		viper.Set("auth.lmsPasswordFallback", false)
	}
	if os.Getenv("LEGACY_POSTGRES_ENABLED") == "true" {
		viper.Set("legacyPostgres.enabled", true)
	} else if os.Getenv("LEGACY_POSTGRES_ENABLED") == "false" {
		viper.Set("legacyPostgres.enabled", false)
	}
	if os.Getenv("LK_SSO_WITH_LMS_ENABLED") == "true" {
		viper.Set("oidc.enabled", true)
	}
	if os.Getenv("OIDC_ISSUER") != "" {
		viper.Set("oidc.issuer", os.Getenv("OIDC_ISSUER"))
	}
	if os.Getenv("OIDC_AUTHORIZATION_ENDPOINT") != "" {
		viper.Set("oidc.authorizationEndpoint", os.Getenv("OIDC_AUTHORIZATION_ENDPOINT"))
	}
	if os.Getenv("OIDC_TOKEN_ENDPOINT") != "" {
		viper.Set("oidc.tokenEndpoint", os.Getenv("OIDC_TOKEN_ENDPOINT"))
	}
	if os.Getenv("OIDC_JWKS_URI") != "" {
		viper.Set("oidc.jwksUri", os.Getenv("OIDC_JWKS_URI"))
	}
	if os.Getenv("OIDC_CLIENT_ID") != "" {
		viper.Set("oidc.clientId", os.Getenv("OIDC_CLIENT_ID"))
	}
	if v := os.Getenv("OIDC_ALLOW_MOCK_AUDIENCE"); v != "" {
		viper.Set("oidc.allowMockAudience", strings.EqualFold(v, "true") || v == "1")
	}
	if os.Getenv("OIDC_AUDIENCE") != "" {
		viper.Set("oidc.audience", os.Getenv("OIDC_AUDIENCE"))
	}
	if os.Getenv("OIDC_SCOPES") != "" {
		viper.Set("oidc.scopes", os.Getenv("OIDC_SCOPES"))
	}
	if os.Getenv("OIDC_REDIRECT_URI") != "" {
		viper.Set("oidc.redirectUri", os.Getenv("OIDC_REDIRECT_URI"))
	}
	if os.Getenv("OIDC_LOGOUT_ENDPOINT") != "" {
		viper.Set("oidc.logoutEndpoint", os.Getenv("OIDC_LOGOUT_ENDPOINT"))
	}
	if os.Getenv("OIDC_POST_LOGOUT_REDIRECT_URI") != "" {
		viper.Set("oidc.postLogoutRedirectUri", os.Getenv("OIDC_POST_LOGOUT_REDIRECT_URI"))
	}
	if os.Getenv("OIDC_USERINFO_ENDPOINT") != "" {
		viper.Set("oidc.userinfoEndpoint", os.Getenv("OIDC_USERINFO_ENDPOINT"))
	}
	if os.Getenv("OIDC_FRONTEND_BASE_URL") != "" {
		viper.Set("oidc.frontendBaseUrl", os.Getenv("OIDC_FRONTEND_BASE_URL"))
	}
	if os.Getenv("PORTAL_OUTBOX_ENABLED") == "true" {
		viper.Set("portalOutbox.enabled", true)
	} else if os.Getenv("PORTAL_OUTBOX_ENABLED") == "false" {
		viper.Set("portalOutbox.enabled", false)
	}
	// Open edX notifications in the LK bell (notifications/gateway/lms.go): the LMS service API as the
	// lk-service OAuth2 app. The base defaults to EDX_API_BASE_URL (server-to-server LMS address).
	if os.Getenv("LMS_NOTIFICATIONS_ENABLED") == "true" {
		viper.Set("lmsNotifications.enabled", true)
	} else if os.Getenv("LMS_NOTIFICATIONS_ENABLED") == "false" {
		viper.Set("lmsNotifications.enabled", false)
	}
	if base := strings.TrimSpace(os.Getenv("LMS_NOTIFICATIONS_BASE_URL")); base != "" {
		viper.Set("lmsNotifications.baseUrl", base)
	}
	if os.Getenv("LMS_NOTIFICATIONS_CLIENT_ID") != "" {
		viper.Set("lmsNotifications.clientId", os.Getenv("LMS_NOTIFICATIONS_CLIENT_ID"))
	}
	if os.Getenv("LMS_NOTIFICATIONS_CLIENT_SECRET") != "" {
		viper.Set("lmsNotifications.clientSecret", os.Getenv("LMS_NOTIFICATIONS_CLIENT_SECRET"))
	}
	// LMS users of kid accounts through the LMS service API (package/lmsaccounts), as the same
	// lk-service app; off = INSERT into auth_user over lk_write. Sign-up is only in the LMS.
	if os.Getenv("LMS_ACCOUNTS_API_ENABLED") == "true" {
		viper.Set("lmsAccounts.enabled", true)
	} else if os.Getenv("LMS_ACCOUNTS_API_ENABLED") == "false" {
		viper.Set("lmsAccounts.enabled", false)
	}
	if os.Getenv("ELASTICSEARCH_URL") != "" {
		viper.Set("elasticsearch.url", os.Getenv("ELASTICSEARCH_URL"))
		viper.Set("elasticsearch.enabled", true)
	}
	if os.Getenv("ELASTICSEARCH_ENABLED") == "true" {
		viper.Set("elasticsearch.enabled", true)
	} else if os.Getenv("ELASTICSEARCH_ENABLED") == "false" {
		viper.Set("elasticsearch.enabled", false)
	}
	if os.Getenv("ELASTICSEARCH_INDEX") != "" {
		viper.Set("elasticsearch.index", os.Getenv("ELASTICSEARCH_INDEX"))
	}

	applyEdxAPIBase(os.Getenv("EDX_API_BASE_URL"))
	err := viper.ReadInConfig()
	// After the file: an empty lmsNotifications.baseUrl there must not hide EDX_API_BASE_URL.
	if strings.TrimSpace(viper.GetString("lmsNotifications.baseUrl")) == "" {
		if base := strings.TrimSpace(os.Getenv("EDX_API_BASE_URL")); base != "" {
			viper.Set("lmsNotifications.baseUrl", base)
		}
	}
	return err
}

// edxAPIPaths are the Open edX endpoints the backend calls server-to-server.
var edxAPIPaths = map[string]string{
	"refreshToken":        "/oauth2/access_token",
	"getUser":             "/api/user/v1/me",
	"getCourse":           "/api/courses/v1/courses/",
	"getEnrollment":       "/api/enrollment/v1/enrollments?username=",
	"getCourses":          "/api/courses/v1/courses/",
	"getAllPublicCourses": "/api/courses/v1/courses/?page=",
	"postEnrollment":      "/api/enrollment/v1/enrollment",
	"postRegistration":    "/api/user/v1/account/registration/",
	"postCohort":          "/api/cohorts/v1/courses/",
	"login":               "/api/user/v1/account/login_session/",
	"getLogin":            "/login",
	"getRegistration":     "/register?next=%2F",
}

// applyEdxAPIBase points every api_urls.* key at one LMS (e.g. http://lms:8000 inside
// Tutor's network), so a stand does not silently keep the URLs baked into the image.
// An explicit API_URLS_<KEY> env still wins for a single endpoint.
func applyEdxAPIBase(base string) {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return
	}
	for key, path := range edxAPIPaths {
		if os.Getenv("API_URLS_"+strings.ToUpper(key)) != "" {
			continue
		}
		viper.Set("api_urls."+key, base+path)
	}
}

func InitForTests() error {
	viper.SetConfigName("config-test")
	viper.SetConfigType("yml")
	viper.AddConfigPath("../../package/config")

	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viper.AutomaticEnv()

	err := viper.ReadInConfig()
	return err
}
