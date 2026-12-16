package errors

import (
	"fmt"
	"net/http"

	"github.com/labstack/echo/v4"
)

// ErrServerExited is returned by a task handler when the process is shutting down
// so the worker can requeue the task instead of marking it failed.
var ErrServerExited = fmt.Errorf("server exited")

// ErrCertKeyNotFound is returned when mTLS material is incomplete.
var ErrCertKeyNotFound = fmt.Errorf("cert and key not found")

// HandlerError is one problem in an API error body.
type HandlerError struct {
	Status int    `json:"status,omitempty"`
	Title  string `json:"title,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// ErrorResponse is the JSON body for a failed API request.
type ErrorResponse struct {
	Errors []HandlerError `json:"errors"`
}

func (er HandlerError) Error() string {
	return fmt.Sprintf("code=%d, title=%v, detail=%v", er.Status, er.Title, er.Detail)
}

func (er ErrorResponse) Error() string {
	var msg string
	for _, err := range er.Errors {
		msg += fmt.Sprintf("error: %s \n", err.Error())
	}
	return msg
}

// NewErrorResponse builds an error body with one problem.
func NewErrorResponse(code int, title string, detail string) ErrorResponse {
	return ErrorResponse{Errors: []HandlerError{{
		Status: code,
		Title:  title,
		Detail: detail,
	}}}
}

// NewErrorResponseFromEchoError copies an echo HTTP error into an ErrorResponse.
func NewErrorResponseFromEchoError(echoErr *echo.HTTPError) ErrorResponse {
	detail, ok := echoErr.Message.(string)
	if !ok {
		detail = echoErr.Error()
	}
	return ErrorResponse{Errors: []HandlerError{{
		Status: echoErr.Code,
		Title:  "",
		Detail: detail,
	}}}
}

// ResponseCode returns the HTTP status for an ErrorResponse.
func ResponseCode(response ErrorResponse) int {
	if len(response.Errors) == 0 {
		return http.StatusOK
	}
	if response.Errors[0].Status == 0 {
		return http.StatusInternalServerError
	}
	return response.Errors[0].Status
}

// HTTPErrorHandler writes ErrorResponse and echo HTTP errors as JSON.
func HTTPErrorHandler(err error, c echo.Context) {
	if c.Response().Committed {
		c.Logger().Error(err)
		return
	}

	var code int
	var message ErrorResponse
	if errResp, ok := err.(ErrorResponse); ok {
		code = ResponseCode(errResp)
		message = errResp
	} else if he, ok := err.(*echo.HTTPError); ok {
		message = NewErrorResponseFromEchoError(he)
		code = message.Errors[0].Status
	} else {
		code = http.StatusInternalServerError
		message = NewErrorResponse(code, http.StatusText(code), http.StatusText(code))
	}

	var writeErr error
	if c.Request().Method == http.MethodHead {
		writeErr = c.NoContent(code)
	} else {
		writeErr = c.JSON(code, message)
	}
	if writeErr != nil {
		c.Logger().Error(writeErr)
	}
}
