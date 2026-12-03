package auth

import "context"

type actorSubjectKey struct{}

// WithActorSubject attaches the subject returned by a successful authorization.
func WithActorSubject(ctx context.Context, subject string) context.Context {
	return context.WithValue(ctx, actorSubjectKey{}, subject)
}

func ActorSubject(ctx context.Context) string {
	subject, _ := ctx.Value(actorSubjectKey{}).(string)
	return subject
}
