package client

import (
	"context"
	"os"
	"testing"
	"time"

	booking "auditoria/internal/client/booking"
	extractorocr "auditoria/internal/client/extractorocr"
	formularios "auditoria/internal/client/formularios"
	gestordeinfo "auditoria/internal/client/gestordeinfo"
	gestordocumental "auditoria/internal/client/gestordocumental"
	notificaciones "auditoria/internal/client/notificaciones"
	plantillas "auditoria/internal/client/plantillas"
	reportes "auditoria/internal/client/reportes"
	usuariosroles "auditoria/internal/client/usuariosroles"
)

type responseStatus interface {
	StatusCode() int
}

func TestGeneratedClientsAgainstPrism(t *testing.T) {
	if os.Getenv("PRISM_BOOKING_URL") == "" {
		t.Skip("configurar los PRISM_*_URL mediante pnpm test:externos")
	}

	ctx, cancel := context.WithTimeout(
		WithForwardedHeaders(context.Background(), "Bearer token-de-prueba", "prism-test"),
		30*time.Second,
	)
	defer cancel()
	httpClient := NewHTTPClient()

	bookingClient, err := booking.NewClientWithResponses(os.Getenv("PRISM_BOOKING_URL"), booking.WithHTTPClient(httpClient))
	if err != nil {
		t.Fatal(err)
	}
	bookingResponse, err := bookingClient.ListResourcesWithResponse(ctx, nil)
	assertPrismResponse(t, "booking", bookingResponse, err)

	formulariosClient, err := formularios.NewClientWithResponses(os.Getenv("PRISM_FORMULARIOS_URL"), formularios.WithHTTPClient(httpClient))
	if err != nil {
		t.Fatal(err)
	}
	formulariosResponse, err := formulariosClient.GetHealthWithResponse(ctx)
	assertPrismResponse(t, "formularios", formulariosResponse, err)

	gestorInfoClient, err := gestordeinfo.NewClientWithResponses(os.Getenv("PRISM_GESTOR_INFORMACION_URL"), gestordeinfo.WithHTTPClient(httpClient))
	if err != nil {
		t.Fatal(err)
	}
	gestorInfoResponse, err := gestorInfoClient.GetHealthWithResponse(ctx)
	assertPrismResponse(t, "gestor-de-info", gestorInfoResponse, err)

	gestorDocumentalClient, err := gestordocumental.NewClientWithResponses(os.Getenv("PRISM_GESTOR_DOCUMENTAL_URL"), gestordocumental.WithHTTPClient(httpClient))
	if err != nil {
		t.Fatal(err)
	}
	gestorDocumentalResponse, err := gestorDocumentalClient.SaludProcesoWithResponse(ctx)
	assertPrismResponse(t, "gestor-documental", gestorDocumentalResponse, err)

	plantillasClient, err := plantillas.NewClientWithResponses(os.Getenv("PRISM_PLANTILLAS_URL"), plantillas.WithHTTPClient(httpClient))
	if err != nil {
		t.Fatal(err)
	}
	plantillasResponse, err := plantillasClient.SaludWithResponse(ctx)
	assertPrismResponse(t, "plantillas", plantillasResponse, err)

	notificacionesClient, err := notificaciones.NewClientWithResponses(os.Getenv("PRISM_NOTIFICACIONES_URL"), notificaciones.WithHTTPClient(httpClient))
	if err != nil {
		t.Fatal(err)
	}
	notificacionesResponse, err := notificacionesClient.VerificarVidaWithResponse(ctx)
	assertPrismResponse(t, "notificaciones", notificacionesResponse, err)

	extractorClient, err := extractorocr.NewClientWithResponses(os.Getenv("PRISM_EXTRACTOR_OCR_URL"), extractorocr.WithHTTPClient(httpClient))
	if err != nil {
		t.Fatal(err)
	}
	extractorResponse, err := extractorClient.SaludProcesoWithResponse(ctx)
	assertPrismResponse(t, "extractor-ocr", extractorResponse, err)

	reportesClient, err := reportes.NewClientWithResponses(os.Getenv("PRISM_REPORTES_URL"), reportes.WithHTTPClient(httpClient))
	if err != nil {
		t.Fatal(err)
	}
	reportesResponse, err := reportesClient.ObtenerSaludProcesoWithResponse(ctx)
	assertPrismResponse(t, "reportes", reportesResponse, err)

	usuariosRolesClient, err := usuariosroles.NewClientWithResponses(os.Getenv("PRISM_USUARIOS_ROLES_URL"), usuariosroles.WithHTTPClient(httpClient))
	if err != nil {
		t.Fatal(err)
	}
	usuariosRolesResponse, err := usuariosRolesClient.ObtenerJWKSWithResponse(ctx)
	assertPrismResponse(t, "usuarios-roles", usuariosRolesResponse, err)
}

func assertPrismResponse(t *testing.T, service string, response responseStatus, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: error del cliente generado: %v", service, err)
	}
	if response == nil || response.StatusCode() < 200 || response.StatusCode() >= 300 {
		status := 0
		if response != nil {
			status = response.StatusCode()
		}
		t.Fatalf("%s: Prism respondió con status %d", service, status)
	}
}
