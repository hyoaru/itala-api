package api

import (
	"encoding/json"
	"net/http"

	"github.com/go-playground/validator"
)

func DecodeJSON(r *http.Request, output any) error {
	validate := validator.New()
	if err := json.NewDecoder(r.Body).Decode(output); err != nil {
		return err
	}

	return validate.Struct(output)
}

func DecodeJSONStrict(r *http.Request, output any) error {
	validate := validator.New()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(output); err != nil {
		return err
	}

	return validate.Struct(output)
}
