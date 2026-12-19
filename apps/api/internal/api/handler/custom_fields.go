package handler

import (
	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/service"
)

// wireFields splits a decrypted blob into the type's fields and the custom
// ones (Slice 9.2): both nil when nothing was revealed, an empty list when
// the secret has no custom fields. The service checked
// the custom fields when it decrypted them, so the split doesn't fail.
func wireFields(fields service.SecretFields) (map[string]string, []dto.CustomField) {
	standard, custom, err := service.SplitSecretFields(fields)
	if err != nil || standard == nil {
		return standard, nil
	}
	out := make([]dto.CustomField, len(custom))
	for i := range custom {
		out[i] = dto.CustomField(custom[i])
	}
	return standard, out
}

// serviceCustomFields is the request's custom fields for the service.
func serviceCustomFields(in []dto.CustomField) []service.CustomField {
	if in == nil {
		return nil
	}
	out := make([]service.CustomField, len(in))
	for i := range in {
		out[i] = service.CustomField(in[i])
	}
	return out
}
