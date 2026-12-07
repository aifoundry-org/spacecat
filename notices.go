package spacecat

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/aifoundry-org/spacecat/sharedb"
)

// Notices are what a person should hear about: a comment on their page, a
// reply in a thread they wrote in, a page shared with them, an answer to
// their form. The list of pages shows them, and each user's own Shelley
// passes them on to that user's devices.

// Notice is one such event.
type Notice struct {
	ID        int64     `json:"id"`
	Kind      string    `json:"kind"` // comment | reply | mention | failed | shared | record
	Actor     string    `json:"actor"`
	Agent     bool      `json:"agent"`
	Owner     string    `json:"owner"`
	Slug      string    `json:"slug"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	CommentID *int64    `json:"comment_id,omitempty"`
	URL       string    `json:"url"`
	CreatedAt time.Time `json:"created_at"`
}

// Text says what happened, in one line.
func (n Notice) Text() string {
	who := "@" + n.Actor
	if n.Agent {
		who += "'s Shelley"
	}
	switch n.Kind {
	case "comment":
		return who + " commented on “" + n.Title + "”"
	case "reply":
		return who + " replied on “" + n.Title + "”"
	case "failed":
		return who + " could not answer a comment on “" + n.Title + "”"
	case "mention":
		return who + " mentioned you on “" + n.Title + "”"
	case "shared":
		return who + " shared “" + n.Title + "” with you"
	default:
		return who + " answered “" + n.Title + "”"
	}
}

// tell leaves a notice of what the caller did for each of the recipients
// but the caller, when that is a person.
func (s *Server) tell(r *http.Request, a sharedb.Artifact, kind string, comment *int64, body string, recipients ...string) error {
	v := viewerOf(r)
	if len(body) > 280 {
		body = body[:280] + "…"
	}
	slices.Sort(recipients)
	for _, to := range slices.Compact(recipients) {
		// People hear of what their own Shelley did, not of what they did.
		if !v.Agent && slices.Contains(v.principals(), to) {
			continue
		}
		// One unread "answered" per person and page says it all.
		if kind == "record" {
			n, err := s.store.q.CountUnseenNotices(r.Context(), sharedb.CountUnseenNoticesParams{Recipient: to, Actor: v.Name, Kind: kind, ArtifactID: a.ID})
			if err != nil {
				return err
			}
			if n > 0 {
				continue
			}
		}
		err := s.store.q.CreateNotice(r.Context(), sharedb.CreateNoticeParams{
			Recipient: to, Actor: v.Name, Agent: v.Agent, Kind: kind, ArtifactID: a.ID, CommentID: comment, Body: body,
		})
		if err != nil {
			return err
		}
		s.notify(ownerKey(to))
	}
	return nil
}

func (s *Server) noticeOf(n sharedb.Notice, owner, slug, title string) Notice {
	return Notice{
		ID: n.ID, Kind: n.Kind, Actor: n.Actor, Agent: n.Agent, Owner: owner, Slug: slug, Title: title, Body: n.Body,
		CommentID: n.CommentID, URL: s.BaseURL() + "/@" + owner + "/" + slug, CreatedAt: n.CreatedAt,
	}
}

func (s *Server) handleNotices(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.store.q.ListNotices(r.Context(), viewerOf(r).principals())
	if err != nil {
		return err
	}
	out := []Notice{}
	for _, n := range rows {
		out = append(out, s.noticeOf(n.Notice, n.Owner, n.Slug, n.Title))
	}
	writeJSON(w, 200, out)
	return nil
}

// handleSeen marks the caller's notices read: those of one page, or all.
func (s *Server) handleSeen(w http.ResponseWriter, r *http.Request) error {
	arg := sharedb.MarkNoticesSeenParams{Principals: viewerOf(r).principals()}
	if r.PathValue("slug") != "" {
		a, _, err := s.load(r, roleView)
		if err != nil {
			return err
		}
		arg.ArtifactID = a.ID
	}
	if err := s.store.q.MarkNoticesSeen(r.Context(), arg); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// handleNoticePush gives a user's Shelley the notices it has not yet passed
// on, waiting up to ?wait= seconds for the first.
func (s *Server) handleNoticePush(w http.ResponseWriter, r *http.Request) error {
	v := viewerOf(r)
	if !v.Agent {
		return errf(403, "forbidden", "This is for the user's Shelley.")
	}
	wait, _ := strconv.Atoi(r.URL.Query().Get("wait"))
	ch, cancel := s.subscribe(ownerKey(v.Name))
	defer cancel()
	deadline := time.NewTimer(time.Duration(min(wait, 55)) * time.Second)
	defer deadline.Stop()
	for {
		rows, err := s.store.q.ListUnpushedNotices(r.Context(), v.Name)
		if err != nil {
			return err
		}
		out := []Notice{}
		for _, n := range rows {
			out = append(out, s.noticeOf(n.Notice, n.Owner, n.Slug, n.Title))
		}
		if len(out) == 0 {
			select {
			case <-ch:
				continue
			case <-deadline.C:
			case <-r.Context().Done():
				return nil
			}
		}
		writeJSON(w, 200, out)
		return nil
	}
}

func (s *Server) handleNoticePushed(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return errf(400, "bad_request", "%v", err)
	}
	if err := s.store.q.MarkNoticePushed(r.Context(), sharedb.MarkNoticePushedParams{ID: req.ID, Recipient: viewerOf(r).Name}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
