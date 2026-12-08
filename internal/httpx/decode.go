package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func decodeError(err error) *APIError {
	var maxError *http.MaxBytesError
	if errors.As(err, &maxError) {
		return TooLarge("request body too large")
	}

	var syntaxError *json.SyntaxError
	if errors.As(err, &syntaxError) {
		return BadRequest("request body contains invalid JSON")
	}

	var typeError *json.UnmarshalTypeError
	if errors.As(err, &typeError) {
		if typeError.Field != "" {
			return BadRequest(fmt.Sprintf("field %q has an invalid value", typeError.Field))
		}
		return BadRequest("request body has a field with an invalid value")
	}

	if errors.Is(err, io.EOF) {
		return BadRequest("request body is empty")
	}

	const unknown = "json: unknown field "
	if strings.HasPrefix(err.Error(), unknown) {
		field := strings.Trim(err.Error()[len(unknown):], `"`)
		return BadRequest(fmt.Sprintf("unknown field %q", field))
	}

	return BadRequest("request body could not be parsed")
}

func decodeJSON(r *http.Request, dst any) *APIError {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return decodeError(err)
	}

	// Second value means client sent more than one object
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return BadRequest("request body must contain single JSON object")
	}

	return nil
}
