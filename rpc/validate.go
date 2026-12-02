package rpc

import (
	"context"

	"go.laravel.com/validation"
	"go.laravel.com/web"
)

// Validate checks input against its rules, as r.Validate checks a request
// body. A failure is the same *web.InputError, which the server sends as
// InvalidArgument with a violation for each field.
func Validate[S any](ctx context.Context, input *S) error {
	failed, err := validation.Validate(ctx, input)
	if err != nil {
		return err
	}
	if len(failed) > 0 {
		return &web.InputError{Fields: failed}
	}

	return nil
}
