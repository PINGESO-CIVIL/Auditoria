package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

// ExternalServiceURLs contiene las bases de las APIs que Auditoría consume.
// Las variables siguen la convención <SERVICIO>_URL del DAS.
type ExternalServiceURLs struct {
	Booking          string
	Formularios      string
	GestorDeInfo     string
	GestorDocumental string
	PlantillaReporte string
	Notificaciones   string
	ExtractorOCR     string
	Reportes         string
	UsuariosRoles    string
	AuthJWKS         string
}

type externalURLSpec struct {
	env   string
	field *string
}

// LoadExternalServiceURLs carga y valida las URLs externas configuradas.
// En desarrollo pueden quedar vacías para trabajar con mocks; en producción
// todas las dependencias declaradas deben estar configuradas.
func LoadExternalServiceURLs() (ExternalServiceURLs, error) {
	var urls ExternalServiceURLs
	specs := []externalURLSpec{
		{env: "BOOKING_URL", field: &urls.Booking},
		{env: "FORMULARIOS_URL", field: &urls.Formularios},
		{env: "GESTOR_INFORMACION_URL", field: &urls.GestorDeInfo},
		{env: "GESTOR_DOCUMENTAL_URL", field: &urls.GestorDocumental},
		{env: "PLANTILLAS_URL", field: &urls.PlantillaReporte},
		{env: "NOTIFICACIONES_URL", field: &urls.Notificaciones},
		{env: "EXTRACTOR_OCR_URL", field: &urls.ExtractorOCR},
		{env: "REPORTES_URL", field: &urls.Reportes},
		{env: "USUARIOS_ROLES_URL", field: &urls.UsuariosRoles},
		{env: "AUTH_JWKS_URL", field: &urls.AuthJWKS},
	}

	for _, spec := range specs {
		value := strings.TrimSpace(os.Getenv(spec.env))
		if value == "" {
			if os.Getenv("API_ENV") == "prod" {
				return ExternalServiceURLs{}, fmt.Errorf("falta la variable de entorno obligatoria %s", spec.env)
			}
			continue
		}
		if err := validateExternalURL(spec.env, value); err != nil {
			return ExternalServiceURLs{}, err
		}
		*spec.field = value
	}

	return urls, nil
}

func validateExternalURL(name, value string) error {
	parsed, err := url.ParseRequestURI(value)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("la variable %s debe ser una URL HTTP(S) válida", name)
	}
	return nil
}
