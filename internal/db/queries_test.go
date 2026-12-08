package db_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"resumetitan/internal/db/dbtest"
	"resumetitan/internal/db/sqlcgen"
)

// TestGeneratedQueriesRoundTrip exercises the sqlc layer end to end: create a
// user and a resume, read them back, and confirm a cross-user read misses.
func TestGeneratedQueriesRoundTrip(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	w := d.WriterQueries()
	r := d.ReaderQueries()

	name := "Ada Lovelace"
	user, err := w.CreateUser(ctx, sqlcgen.CreateUserParams{
		Email:        "ADA@example.com",
		PasswordHash: nil,
		Name:         &name,
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	// Email is COLLATE NOCASE, so a lower-case lookup must find it.
	found, err := r.GetUserByEmail(ctx, "ada@example.com")
	if err != nil {
		t.Fatalf("GetUserByEmail: %v", err)
	}
	if found.ID != user.ID {
		t.Errorf("GetUserByEmail id = %d, want %d", found.ID, user.ID)
	}

	resume, err := w.CreateResume(ctx, sqlcgen.CreateResumeParams{
		UserID: user.ID,
		Name:   "Resume",
		Theme:  "professional",
		Font:   "times-new-roman",
		Data:   `{"basics":{"name":"Ada Lovelace"}}`,
	})
	if err != nil {
		t.Fatalf("CreateResume: %v", err)
	}

	list, err := r.ListResumesByUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("ListResumesByUser: %v", err)
	}
	if len(list) != 1 || list[0].ID != resume.ID {
		t.Fatalf("ListResumesByUser = %+v, want one resume with id %d", list, resume.ID)
	}

	// A different user id must not see the resume.
	_, err = r.GetResume(ctx, sqlcgen.GetResumeParams{ID: resume.ID, UserID: user.ID + 1})
	if !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("cross-user GetResume error = %v, want sql.ErrNoRows", err)
	}
}
