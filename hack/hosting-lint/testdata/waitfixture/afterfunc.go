package waitfixture

import "context"

// BadAfterFunc runs its callback on a goroutine a host cannot see; hosting.AfterFunc is the seam.
func BadAfterFunc(ctx context.Context, f func()) {
	context.AfterFunc(ctx, f)
}
