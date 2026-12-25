package video

import (
	"context"
	"errors"
)

// Uploader is implemented by providers that can hand out presigned upload
// URLs so clients can push input media directly to provider storage and
// reference it by public URL. The server never stores the file itself.
type Uploader interface {
	CreateUploadURL(ctx context.Context, contentType string) (*UploadURLs, error)
}

// ErrUploadUnsupported is returned when the active generator cannot hand
// out upload URLs (e.g. the stub generator).
var ErrUploadUnsupported = errors.New("upload urls not supported by this provider")
