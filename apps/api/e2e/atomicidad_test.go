package e2e

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestAtomicidadLotes(t *testing.T) {
	dsn := os.Getenv("E2E_DATABASE_URL")
	if dsn == "" {
		t.Skip("configura E2E_DATABASE_URL con una base de pruebas migrada con Goose")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	// Cada ejecución usa su propia tabla, con el esquema aplicado por Goose.
	schema := "e2e_" + hex.EncodeToString(randBytes(t))
	table := schema + ".audit_events"
	execSQL(t, ctx, db, "CREATE SCHEMA "+schema)
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := db.ExecContext(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("limpiar esquema temporal: %v", err)
		}
	}()
	execSQL(t, ctx, db, "CREATE TABLE "+table+" (LIKE public.audit_events INCLUDING ALL)")
	// El segundo evento es válido para la API y PostgreSQL lo rechaza al insertarlo.
	execSQL(t, ctx, db, "ALTER TABLE "+table+" ADD CONSTRAINT e2e_rechazo CHECK (event_type <> 'rechazo_e2e')")

	apiDSN, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	params := apiDSN.Query()
	params.Set("search_path", schema)
	apiDSN.RawQuery = params.Encode()
	baseURL, stopAPI := startAPI(t, ctx, apiDSN.String())
	defer stopAPI()

	client := &http.Client{Timeout: 8 * time.Second}
	sendBatch := func(secondType string) (int, []byte) {
		t.Helper()
		event := func(kind string) map[string]string {
			return map[string]string{
				"timestamp": "2026-01-02T03:04:05Z", "level": "info",
				"service": "auditoria-e2e", "event_type": kind, "message": "Prueba de atomicidad",
			}
		}
		body, err := json.Marshal(map[string]any{"events": []any{event("primer_evento"), event(secondType)}})
		if err != nil {
			t.Fatal(err)
		}
		res, err := client.Post(baseURL+"/api/v1/eventos/lotes", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		result, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, result
	}
	assertRows := func(want int) int {
		t.Helper()
		var count int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != want {
			t.Fatalf("filas persistidas: %d, se esperaban %d", count, want)
		}
		return count
	}

	status, body := sendBatch("rechazo_e2e")
	var problem struct {
		Status int    `json:"status"`
		Detail string `json:"detail"`
	}
	if status != http.StatusInternalServerError || json.Unmarshal(body, &problem) != nil ||
		problem.Status != status || problem.Detail != "No fue posible procesar la solicitud en este momento" {
		t.Fatalf("se esperaba 500 con error genérico; HTTP %d: %s", status, body)
	}
	rejectedStatus := status
	rejectedRows := assertRows(0)

	status, body = sendBatch("segundo_evento")
	if status != http.StatusAccepted {
		t.Fatalf("se esperaba 202 para el lote válido; HTTP %d: %s", status, body)
	}
	var accepted struct {
		Status        string `json:"status"`
		AcceptedCount int    `json:"accepted_count"`
	}
	if err := json.Unmarshal(body, &accepted); err != nil {
		t.Fatalf("decodificar la respuesta del lote válido: %v", err)
	}
	acceptedRows := assertRows(2)

	report := struct {
		Rejected struct {
			HTTPStatus    int    `json:"http_status"`
			ProblemStatus int    `json:"problem_status"`
			Detail        string `json:"detail"`
			PersistedRows int    `json:"persisted_rows"`
		} `json:"rejected_batch"`
		Accepted struct {
			HTTPStatus    int    `json:"http_status"`
			Status        string `json:"status"`
			AcceptedCount int    `json:"accepted_count"`
			PersistedRows int    `json:"persisted_rows"`
		} `json:"accepted_batch"`
	}{}
	report.Rejected.HTTPStatus = rejectedStatus
	report.Rejected.ProblemStatus = problem.Status
	report.Rejected.Detail = problem.Detail
	report.Rejected.PersistedRows = rejectedRows
	report.Accepted.HTTPStatus = status
	report.Accepted.Status = accepted.Status
	report.Accepted.AcceptedCount = accepted.AcceptedCount
	report.Accepted.PersistedRows = acceptedRows
	assertGolden(t, report)
}

func assertGolden(t *testing.T, report any) {
	t.Helper()
	actual, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	expected, err := os.ReadFile(filepath.Join("testdata", "atomicidad_lotes.golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	expected = bytes.ReplaceAll(expected, []byte("\r\n"), []byte("\n"))
	if !bytes.Equal(bytes.TrimSpace(expected), actual) {
		t.Fatalf("el reporte difiere del golden\nEsperado:\n%s\nObtenido:\n%s", expected, actual)
	}
}

func randBytes(t *testing.T) []byte {
	t.Helper()
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}
	return random
}

func execSQL(t *testing.T, ctx context.Context, db *sql.DB, stmt string) {
	t.Helper()
	if _, err := db.ExecContext(ctx, stmt); err != nil {
		t.Fatal(err)
	}
}

func startAPI(t *testing.T, ctx context.Context, dsn string) (string, func()) {
	t.Helper()
	tmp := t.TempDir()
	binary := filepath.Join(tmp, "auditoria-api.exe")
	coverageDir := os.Getenv("E2E_COVER_DIR")
	args := []string{"build"}
	if coverageDir != "" {
		args = append(args, "-cover", "-covermode=atomic")
	}
	args = append(args, "-o", binary, "./cmd/api")
	build := exec.CommandContext(ctx, "go", args...)
	build.Dir = ".."
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("compilar API: %v\n%s", err, output)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	address := listener.Addr().String()
	_ = listener.Close()

	logFile, err := os.Create(filepath.Join(tmp, "api.log"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, binary)
	cmd.Env = append(os.Environ(),
		"API_ENV=dev", "API_PORT="+strconv.Itoa(port), "DATABASE_URL="+dsn,
		"AUTH_JWKS_URL=", "AUTH_ISSUER=", "AUTH_AUDIENCE=",
		"GOCOVERDIR="+coverageDir,
	)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		t.Fatal(err)
	}
	stop := func() {
		if coverageDir == "" {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		} else if err := cmd.Process.Signal(os.Interrupt); err != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.Errorf("detener API para guardar cobertura: %v", err)
		} else if err := cmd.Wait(); err != nil {
			t.Errorf("guardar cobertura al salir de la API: %v", err)
		}
		_ = logFile.Close()
		if t.Failed() {
			if output, err := os.ReadFile(logFile.Name()); err == nil {
				t.Logf("Salida de la API:\n%s", output)
			}
		}
	}
	baseURL := "http://" + address
	client := &http.Client{Timeout: time.Second}
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if res, err := client.Get(baseURL + "/readyz"); err == nil {
			_ = res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return baseURL, stop
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Errorf("la API no estuvo lista en el puerto %d", port)
	stop()
	t.FailNow()
	return "", nil
}
