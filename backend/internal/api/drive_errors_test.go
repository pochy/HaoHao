package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/haohao/backend/internal/platform"
	"example.com/haohao/backend/internal/service"

	"github.com/gin-gonic/gin"
)

func TestDriveProblemFromCodedInvalidInput(t *testing.T) {
	ctx := platform.ContextWithRequestMetadata(context.Background(), platform.RequestMetadata{RequestID: "req-123"})
	err := service.NewDriveCodedError(service.ErrDriveInvalidInput, service.DriveErrorFilenameRequired, "Filename is required.")

	problem := driveProblemFromError(ctx, err)

	if problem.Status != http.StatusBadRequest {
		t.Fatalf("Status = %d, want %d", problem.Status, http.StatusBadRequest)
	}
	if problem.Detail != "Filename is required." {
		t.Fatalf("Detail = %q", problem.Detail)
	}
	if problem.Type != "urn:haohao:error:drive.filename_required" {
		t.Fatalf("Type = %q", problem.Type)
	}
	if problem.Instance != "urn:haohao:request:req-123" {
		t.Fatalf("Instance = %q", problem.Instance)
	}
}

func TestDriveProblemFromFileTooLarge(t *testing.T) {
	err := service.NewDriveCodedError(service.ErrInvalidFileInput, service.DriveErrorFileTooLarge, "File exceeds the Drive upload limit of 10 MB.")

	problem := driveProblemFromError(context.Background(), err)

	if problem.Status != http.StatusRequestEntityTooLarge {
		t.Fatalf("Status = %d, want %d", problem.Status, http.StatusRequestEntityTooLarge)
	}
	if problem.Type != "urn:haohao:error:drive.file_too_large" {
		t.Fatalf("Type = %q", problem.Type)
	}
	if problem.Detail != "File exceeds the Drive upload limit of 10 MB." {
		t.Fatalf("Detail = %q", problem.Detail)
	}
}

func TestDriveProblemFromStorageCapacityError(t *testing.T) {
	ctx := platform.ContextWithRequestMetadata(context.Background(), platform.RequestMetadata{RequestID: "req-storage"})
	err := service.ErrFileStorageCapacityExceeded

	problem := driveProblemFromError(ctx, err)

	if problem.Status != http.StatusInsufficientStorage {
		t.Fatalf("Status = %d, want %d", problem.Status, http.StatusInsufficientStorage)
	}
	if problem.Type != "urn:haohao:error:drive.storage_capacity_exhausted" {
		t.Fatalf("Type = %q", problem.Type)
	}
	if strings.Contains(problem.Detail, err.Error()) {
		t.Fatalf("Detail leaked internal error: %q", problem.Detail)
	}
	if problem.Instance != "urn:haohao:request:req-storage" {
		t.Fatalf("Instance = %q", problem.Instance)
	}
}

func TestDriveProblemFromInternalErrorDoesNotLeakDetail(t *testing.T) {
	ctx := platform.ContextWithRequestMetadata(context.Background(), platform.RequestMetadata{RequestID: "req-500"})

	problem := driveProblemFromError(ctx, errors.New("database password leaked"))

	if problem.Status != http.StatusInternalServerError {
		t.Fatalf("Status = %d, want %d", problem.Status, http.StatusInternalServerError)
	}
	if strings.Contains(problem.Detail, "database password leaked") {
		t.Fatalf("Detail leaked internal error: %q", problem.Detail)
	}
	if problem.Instance != "urn:haohao:request:req-500" {
		t.Fatalf("Instance = %q", problem.Instance)
	}
}

func TestWriteRawDriveErrorWritesProblemAndLogFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	ctx := platform.ContextWithRequestMetadata(context.Background(), platform.RequestMetadata{RequestID: "req-raw"})
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/drive/files", nil).WithContext(ctx)
	err := service.NewDriveCodedError(service.ErrInvalidFileInput, service.DriveErrorFileTooLarge, "File exceeds the Drive upload limit of 10 MB.")

	writeRawDriveError(c, err)

	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusRequestEntityTooLarge)
	}
	var body driveProblem
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Type != "urn:haohao:error:drive.file_too_large" {
		t.Fatalf("body.Type = %q", body.Type)
	}
	if body.Instance != "urn:haohao:request:req-raw" {
		t.Fatalf("body.Instance = %q", body.Instance)
	}
	if value, _ := c.Get("error_type"); value != body.Type {
		t.Fatalf("error_type = %#v, want %q", value, body.Type)
	}
	if value, _ := c.Get("error_detail"); value != body.Detail {
		t.Fatalf("error_detail = %#v, want %q", value, body.Detail)
	}
}

func TestWriteRawDriveErrorLogsInternalErrorWithStack(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var output bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&output, nil)))
	t.Cleanup(func() {
		slog.SetDefault(previous)
	})

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	ctx := platform.ContextWithRequestMetadata(context.Background(), platform.RequestMetadata{RequestID: "req-raw-500"})
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/drive/files", nil).WithContext(ctx)

	writeRawDriveError(c, service.ErrFileStorageCapacityExceeded)

	if recorder.Code != http.StatusInsufficientStorage {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusInsufficientStorage)
	}
	logLine := output.String()
	for _, want := range []string{
		`"msg":"application error"`,
		`"log_type":"application_error"`,
		`"request_id":"req-raw-500"`,
		`"error":"file storage capacity exceeded"`,
		`"error_type":"*errors.errorString"`,
		`"stack":`,
	} {
		if !strings.Contains(logLine, want) {
			t.Fatalf("log line %q does not contain %q", logLine, want)
		}
	}
}
