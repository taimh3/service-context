package scylla

import (
	"github.com/gocql/gocql"
	"github.com/scylladb/gocqlx/v3"
)

type scyllaRepo struct {
	session           *gocql.Session  // shared ScyllaDB session (owned by the component)
	sessionWithGocqlX *gocqlx.Session // same session wrapped by gocqlx
}

func NewScyllaRepo(session *gocql.Session, sessionWithGocqlX *gocqlx.Session) *scyllaRepo {
	return &scyllaRepo{
		session:           session,
		sessionWithGocqlX: sessionWithGocqlX,
	}
}
