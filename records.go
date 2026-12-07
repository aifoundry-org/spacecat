package spacecat

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/aifoundry-org/spacecat/sharedb"
)

// Records are what a page's readers save through it: a form's answers, a
// poll's votes, a checklist's ticks. A page is sandboxed and cannot reach
// the service, so the viewer saves for it, in the reader's name. Everyone
// who can open the page can read its records.

const (
	maxRecordBytes = 16 << 10
	maxRecords     = 5000
)

// Record is one saved object.
type Record struct {
	ID         int64           `json:"id"`
	Collection string          `json:"collection"`
	Author     string          `json:"author"`
	Data       json.RawMessage `json:"data"`
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  time.Time       `json:"updated_at"`
}

func recordOf(r sharedb.Record) Record {
	return Record{ID: r.ID, Collection: r.Collection, Author: r.Author, Data: json.RawMessage(r.Data), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

func (s *Server) handleRecords(w http.ResponseWriter, r *http.Request) error {
	a, _, err := s.load(r, roleView)
	if err != nil {
		return err
	}
	rows, err := s.store.q.ListRecords(r.Context(), sharedb.ListRecordsParams{ArtifactID: a.ID, Collection: r.URL.Query().Get("collection")})
	if err != nil {
		return err
	}
	out := []Record{}
	for _, row := range rows {
		out = append(out, recordOf(row))
	}
	writeJSON(w, 200, out)
	return nil
}

// recordData reads a request's "data", which must be a JSON object.
func recordData(w http.ResponseWriter, r *http.Request) (collection, data string, err error) {
	var req struct {
		Collection string          `json:"collection"`
		Data       json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRecordBytes)).Decode(&req); err != nil {
		return "", "", errf(400, "bad_request", "A record is a JSON object of at most %d KB: %v", maxRecordBytes>>10, err)
	}
	var obj map[string]any
	if err := json.Unmarshal(req.Data, &obj); err != nil || obj == nil {
		return "", "", errf(400, "bad_request", `"data" must be a JSON object.`)
	}
	return req.Collection, string(req.Data), nil
}

func (s *Server) handleCreateRecord(w http.ResponseWriter, r *http.Request) error {
	a, _, err := s.load(r, roleView)
	if err != nil {
		return err
	}
	collection, data, err := recordData(w, r)
	if err != nil {
		return err
	}
	if collection == "" || len(collection) > 64 {
		return errf(400, "bad_request", "Name the collection the record goes in (at most 64 characters).")
	}
	n, err := s.store.q.CountRecords(r.Context(), a.ID)
	if err != nil {
		return err
	}
	if n >= maxRecords {
		return errf(409, "full", "This page already holds %d records. Its owner can delete some.", maxRecords)
	}
	v := viewerOf(r)
	row, err := s.store.q.CreateRecord(r.Context(), sharedb.CreateRecordParams{ArtifactID: a.ID, Collection: collection, Author: v.Name, Data: data})
	if err != nil {
		return err
	}
	if err := s.tell(r, a, "record", nil, collection, a.Owner); err != nil {
		return err
	}
	s.notify(artifactKey(a.ID))
	writeJSON(w, 200, recordOf(row))
	return nil
}

// record loads the record a request names, which its author and the
// page's owner and editors may change.
func (s *Server) record(r *http.Request) (sharedb.Artifact, sharedb.Record, error) {
	a, role, err := s.load(r, roleView)
	if err != nil {
		return a, sharedb.Record{}, err
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	row, err := s.store.q.GetRecord(r.Context(), sharedb.GetRecordParams{ID: id, ArtifactID: a.ID})
	if errors.Is(err, sql.ErrNoRows) {
		return a, row, errf(404, "not_found", "No record %s on this page.", r.PathValue("id"))
	}
	if err == nil && row.Author != viewerOf(r).Name && role < roleEdit {
		err = errf(403, "forbidden", "Only its author, @%s, or the page's owner and editors can change this record.", row.Author)
	}
	return a, row, err
}

func (s *Server) handleUpdateRecord(w http.ResponseWriter, r *http.Request) error {
	a, row, err := s.record(r)
	if err != nil {
		return err
	}
	_, data, err := recordData(w, r)
	if err != nil {
		return err
	}
	if row, err = s.store.q.UpdateRecord(r.Context(), sharedb.UpdateRecordParams{Data: data, ID: row.ID}); err != nil {
		return err
	}
	s.notify(artifactKey(a.ID))
	writeJSON(w, 200, recordOf(row))
	return nil
}

func (s *Server) handleDeleteRecord(w http.ResponseWriter, r *http.Request) error {
	a, row, err := s.record(r)
	if err != nil {
		return err
	}
	if err := s.store.q.DeleteRecord(r.Context(), row.ID); err != nil {
		return err
	}
	s.notify(artifactKey(a.ID))
	w.WriteHeader(http.StatusNoContent)
	return nil
}
