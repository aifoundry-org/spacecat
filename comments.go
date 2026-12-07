package spacecat

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aifoundry-org/spacecat/client"
	"github.com/aifoundry-org/spacecat/sharedb"
)

// Emoji is the fixed set a comment can be reacted to with.
var Emoji = []string{"👍", "👎", "❤️", "🎉", "😄", "🤔", "👀", "🙏", "✅", "❌", "🔥", "🚀"}

type reactionJSON struct {
	Emoji string   `json:"emoji"`
	By    []string `json:"by"`
}

type commentJSON struct {
	ID        int64  `json:"id"`
	ParentID  *int64 `json:"parent_id,omitempty"`
	Author    string `json:"author"`
	Agent     bool   `json:"agent"`
	Version   int64  `json:"version"`
	Block     string `json:"block,omitempty"`
	BlockText string `json:"block_text,omitempty"`
	Quote     string `json:"quote,omitempty"`
	Body      string `json:"body"`
	Resolved  bool   `json:"resolved"`
	Asked     bool   `json:"asked"`     // meant for the page's Shelley
	Delivered bool   `json:"delivered"` // and that Shelley has it
	Answered  bool   `json:"answered"`  // and has replied or finished
	// Research: the page's Shelley says this needs finding out in the conversation behind the page.
	Research bool `json:"research,omitempty"`
	Handed   bool `json:"handed,omitempty"` // and that conversation has been asked
	// Failed says why the page's Shelley could not answer this.
	Failed    string         `json:"failed,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
	Reactions []reactionJSON `json:"reactions"`
	Replies   []commentJSON  `json:"replies"`
}

func commentOf(c sharedb.Comment) commentJSON {
	return commentJSON{
		ID: c.ID, ParentID: c.ParentID, Author: c.Author, Agent: c.Agent, Version: c.Version,
		Block: c.Block, BlockText: c.BlockText, Quote: c.Quote, Body: c.Body, Resolved: c.Resolved, Asked: c.Asked, Delivered: c.Delivered, Answered: c.Answered, Research: c.Research, Handed: c.Handed, Failed: c.Failed,
		CreatedAt: c.CreatedAt, Reactions: []reactionJSON{}, Replies: []commentJSON{},
	}
}

// handleComments returns the threads: top-level comments, each with its replies.
func (s *Server) handleComments(w http.ResponseWriter, r *http.Request) error {
	a, _, err := s.load(r, roleView)
	if err != nil {
		return err
	}
	rows, err := s.store.q.ListComments(r.Context(), a.ID)
	if err != nil {
		return err
	}
	reactions, err := s.store.q.ListReactions(r.Context(), a.ID)
	if err != nil {
		return err
	}
	byComment := map[int64][]reactionJSON{}
	for _, re := range reactions {
		list := byComment[re.CommentID]
		i := slices.IndexFunc(list, func(x reactionJSON) bool { return x.Emoji == re.Emoji })
		if i < 0 {
			list = append(list, reactionJSON{Emoji: re.Emoji})
			i = len(list) - 1
		}
		list[i].By = append(list[i].By, re.Author)
		byComment[re.CommentID] = list
	}
	threads := []commentJSON{}
	index := map[int64]int{}
	for _, c := range rows {
		cj := commentOf(c)
		if rs := byComment[c.ID]; rs != nil {
			cj.Reactions = rs
		}
		if c.ParentID == nil {
			index[c.ID] = len(threads)
			threads = append(threads, cj)
		} else if i, ok := index[*c.ParentID]; ok {
			threads[i].Replies = append(threads[i].Replies, cj)
		}
	}
	writeJSON(w, 200, threads)
	return nil
}

// mentionRE finds @name and @login@example.com in a comment.
var mentionRE = regexp.MustCompile(`(?:^|[^\w@.])@([\w.-]+(?:@[\w.-]+)?)`)

func (s *Server) handleCreateComment(w http.ResponseWriter, r *http.Request) error {
	a, role, err := s.load(r, roleView)
	if err != nil {
		return err
	}
	var req struct {
		ParentID  *int64 `json:"parent_id"`
		Block     string `json:"block"`
		BlockText string `json:"block_text"`
		Quote     string `json:"quote"`
		Body      string `json:"body"`
		Research  bool   `json:"research"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		return errf(400, "bad_request", "%v", err)
	}
	if strings.TrimSpace(req.Body) == "" {
		return errf(400, "bad_request", "A comment needs a body.")
	}
	ctx := r.Context()
	v := viewerOf(r)
	// What reaches the owner's Shelley is acted on with the owner's powers,
	// so only people the owner trusts with the page can ask it directly, and
	// its own comments never come back to it.
	ours := v.Agent && v.Name == a.Owner
	asked := strings.Contains(req.Body, "@shelley") && role >= roleEdit && !ours
	if req.Research && (!ours || req.ParentID != nil) {
		return errf(400, "bad_request", "Only the page's own Shelley marks a comment as needing research, and only a comment that opens a thread.")
	}
	if req.ParentID != nil {
		parent, err := s.store.q.GetComment(ctx, sharedb.GetCommentParams{ID: *req.ParentID, ArtifactID: a.ID})
		if errors.Is(err, sql.ErrNoRows) {
			return errf(404, "not_found", "No comment %d on this page.", *req.ParentID)
		}
		if err != nil {
			return err
		}
		if parent.ParentID != nil { // threads are one level deep
			req.ParentID = parent.ParentID
			if parent, err = s.store.q.GetComment(ctx, sharedb.GetCommentParams{ID: *req.ParentID, ArtifactID: a.ID}); err != nil {
				return err
			}
		}
		// A thread the page's Shelley opened is its question: what those
		// people answer there is for it, named or not.
		if parent.Agent && parent.Author == a.Owner && role >= roleEdit && !v.Agent {
			asked = true
		}
		req.Block, req.BlockText, req.Quote = "", "", ""
	}
	latest, err := s.latest(ctx, a)
	if err != nil {
		return err
	}
	c, err := s.store.q.CreateComment(ctx, sharedb.CreateCommentParams{
		ArtifactID: a.ID, ParentID: req.ParentID, Author: v.Name, Agent: v.Agent, Version: latest.Number,
		Block: req.Block, BlockText: req.BlockText, Quote: req.Quote, Body: req.Body,
		Asked: asked, Research: req.Research,
	})
	if err != nil {
		return err
	}
	// The owner hears of every comment, and the people in a thread of its replies.
	kind, to := "comment", []string{a.Owner}
	if c.ParentID != nil {
		kind = "reply"
		authors, err := s.store.q.ThreadAuthors(ctx, *c.ParentID)
		if err != nil {
			return err
		}
		to = append(to, authors...)
		// The page's Shelley replying is its answer to what the thread asked.
		if ours {
			if err := s.store.q.MarkThreadAnswered(ctx, *c.ParentID); err != nil {
				return err
			}
		}
	}
	if err := s.tell(r, a, kind, &c.ID, c.Body, to...); err != nil {
		return err
	}
	// People with access who are named with @ hear of it too.
	people, err := s.people(ctx, a)
	if err != nil {
		return err
	}
	var named []string
	for _, m := range mentionRE.FindAllStringSubmatch(c.Body, -1) {
		if slices.Contains(people, m[1]) && !slices.Contains(to, m[1]) {
			named = append(named, m[1])
		}
	}
	if err := s.tell(r, a, "mention", &c.ID, c.Body, named...); err != nil {
		return err
	}
	s.notify(artifactKey(a.ID), ownerKey(a.Owner))
	writeJSON(w, 200, commentOf(c))
	return nil
}

func (s *Server) comment(r *http.Request, need int) (sharedb.Artifact, sharedb.Comment, int, error) {
	a, role, err := s.load(r, need)
	if err != nil {
		return a, sharedb.Comment{}, role, err
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	c, err := s.store.q.GetComment(r.Context(), sharedb.GetCommentParams{ID: id, ArtifactID: a.ID})
	if errors.Is(err, sql.ErrNoRows) {
		return a, c, role, errf(404, "not_found", "No comment %s on this page.", r.PathValue("id"))
	}
	return a, c, role, err
}

func (s *Server) handlePatchComment(w http.ResponseWriter, r *http.Request) error {
	a, c, _, err := s.comment(r, roleView)
	if err != nil {
		return err
	}
	var req struct {
		Resolved bool `json:"resolved"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return errf(400, "bad_request", "%v", err)
	}
	if c.ParentID != nil {
		c.ID = *c.ParentID // a thread is resolved as a whole
	}
	if err := s.store.q.SetCommentResolved(r.Context(), sharedb.SetCommentResolvedParams{Resolved: req.Resolved, ID: c.ID}); err != nil {
		return err
	}
	s.notify(artifactKey(a.ID))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) handleDeleteComment(w http.ResponseWriter, r *http.Request) error {
	a, c, role, err := s.comment(r, roleView)
	if err != nil {
		return err
	}
	if c.Author != viewerOf(r).Name && role < roleOwner {
		return errf(403, "forbidden", "Only its author, @%s, or the page's owner can delete this comment.", c.Author)
	}
	if err := s.store.q.DeleteComment(r.Context(), c.ID); err != nil {
		return err
	}
	s.notify(artifactKey(a.ID))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// handleAsk lets the owner pass anyone's comment on to their Shelley.
func (s *Server) handleAsk(w http.ResponseWriter, r *http.Request) error {
	a, c, _, err := s.comment(r, roleOwner)
	if err != nil {
		return err
	}
	if a.ConversationID == "" {
		return errf(409, "not_listening", "No Shelley conversation is attached to this page. Publish it from one to attach it.")
	}
	if err := s.store.q.SetCommentAsked(r.Context(), c.ID); err != nil {
		return err
	}
	s.notify(artifactKey(a.ID), ownerKey(a.Owner))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// handleReact toggles the viewer's reaction.
func (s *Server) handleReact(w http.ResponseWriter, r *http.Request) error {
	a, c, _, err := s.comment(r, roleView)
	if err != nil {
		return err
	}
	var req struct {
		Emoji string `json:"emoji"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return errf(400, "bad_request", "%v", err)
	}
	if !slices.Contains(Emoji, req.Emoji) {
		return errf(400, "bad_request", "React with one of: %s", strings.Join(Emoji, " "))
	}
	who := viewerOf(r).Name
	n, err := s.store.q.AddReaction(r.Context(), sharedb.AddReactionParams{CommentID: c.ID, Author: who, Emoji: req.Emoji})
	if err != nil {
		return err
	}
	if n == 0 {
		if err := s.store.q.DeleteReaction(r.Context(), sharedb.DeleteReactionParams{CommentID: c.ID, Author: who, Emoji: req.Emoji}); err != nil {
			return err
		}
	}
	s.notify(artifactKey(a.ID))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// --- the owner's Shelley takes comments that mention @shelley ---

// handleInbox returns the caller's undelivered mentions, waiting up to
// ?wait= seconds for one to arrive.
func (s *Server) handleInbox(w http.ResponseWriter, r *http.Request) error {
	v := viewerOf(r)
	if !v.Agent {
		return errf(403, "forbidden", "The inbox is for the owner's Shelley.")
	}
	wait, _ := strconv.Atoi(r.URL.Query().Get("wait"))
	only := r.URL.Query().Get("conversation")
	if only == "" {
		s.taking(v.Name)
		defer s.taking(v.Name)
	}
	ch, cancel := s.subscribe(ownerKey(v.Name))
	defer cancel()
	deadline := time.NewTimer(time.Duration(min(wait, 55)) * time.Second)
	defer deadline.Stop()
	for {
		rows, err := s.store.q.ListMentions(r.Context(), v.Name)
		if err != nil {
			return err
		}
		{
			out := []client.Mention{}
			for _, c := range rows {
				if only != "" && c.ConversationID != only {
					continue
				}
				m := client.Mention{
					ID: c.ID, ThreadID: c.ID, Owner: c.Owner, Slug: c.Slug, Title: c.Title, ConversationID: c.ConversationID,
					Author: c.Author, Agent: c.Agent, Block: c.Block, BlockText: c.BlockText, Quote: c.Quote, Body: c.Body,
					URL: s.BaseURL() + "/@" + c.Owner + "/" + c.Slug,
				}
				if c.ParentID != nil {
					m.ThreadID = *c.ParentID
					parent, err := s.store.q.GetComment(r.Context(), sharedb.GetCommentParams{ID: m.ThreadID, ArtifactID: c.ArtifactID})
					if err != nil {
						return err
					}
					m.Block, m.BlockText, m.Quote = parent.Block, parent.BlockText, parent.Quote
				}
				out = append(out, m)
			}
			if len(out) > 0 {
				writeJSON(w, 200, out)
				return nil
			}
		}
		select {
		case <-ch:
		case <-deadline.C:
			writeJSON(w, 200, []client.Mention{})
			return nil
		case <-r.Context().Done():
			return nil
		}
	}
}

// handleInboxWaiting lists the caller's conversations that were handed a
// comment and have neither answered nor failed.
func (s *Server) handleInboxWaiting(w http.ResponseWriter, r *http.Request) error {
	v := viewerOf(r)
	if !v.Agent {
		return errf(403, "forbidden", "The inbox is for the owner's Shelley.")
	}
	ids, err := s.store.q.ListWaitingConversations(r.Context(), v.Name)
	if err != nil {
		return err
	}
	writeJSON(w, 200, append([]string{}, ids...))
	return nil
}

// taking notes that user's agent asked for its whole inbox.
func (s *Server) taking(user string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.took[user] = time.Now()
}

// delivers reports whether user's Shelley takes comments to their
// conversations itself, so that no conversation need listen for its own.
func (s *Server) delivers(user string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.took[user]) < 2*time.Minute
}

// handleInboxDone is a Shelley saying that a conversation's turn ended. With
// no error the comments it was given are dealt with, replied to or not; with
// one they stay open and say why. No conversation_id means all of the
// caller's: what a Shelley says when it starts and no turn survived.
func (s *Server) handleInboxDone(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		ConversationID string `json:"conversation_id"`
		Error          string `json:"error"`
		// ID narrows a failure to one comment.
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return errf(400, "bad_request", "%v", err)
	}
	ctx, owner := r.Context(), viewerOf(r).Name
	if req.Error == "" {
		if req.ConversationID == "" {
			return errf(400, "bad_request", "Name the conversation.")
		}
		arg := sharedb.MarkConversationAnsweredParams{Owner: owner, ConversationID: req.ConversationID}
		if err := s.store.q.MarkConversationAnswered(ctx, arg); err != nil {
			return err
		}
		ids, err := s.store.q.ListConversationArtifacts(ctx, sharedb.ListConversationArtifactsParams(arg))
		if err != nil {
			return err
		}
		for _, id := range ids {
			s.notify(artifactKey(id))
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	if len(req.Error) > 200 {
		req.Error = req.Error[:200] + "…"
	}
	failed, err := s.store.q.MarkConversationFailed(ctx, sharedb.MarkConversationFailedParams{Failed: req.Error, ID: req.ID, Owner: owner, ConversationID: req.ConversationID})
	if err != nil {
		return err
	}
	for _, c := range failed {
		a, err := s.store.q.GetArtifactByID(ctx, c.ArtifactID)
		if err != nil {
			return err
		}
		// Only the owner can do something about it.
		if err := s.tell(r, a, "failed", &c.ID, req.Error, owner); err != nil {
			return err
		}
		s.notify(artifactKey(c.ArtifactID))
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// handleRetry gives a comment Shelley could not answer to it again.
func (s *Server) handleRetry(w http.ResponseWriter, r *http.Request) error {
	a, c, _, err := s.comment(r, roleOwner)
	if err != nil {
		return err
	}
	if viewerOf(r).Agent {
		return errf(403, "forbidden", "Trying again is the owner's call, not their Shelley's.")
	}
	if c.Failed == "" {
		return errf(409, "not_failed", "Shelley did not fail on this comment.")
	}
	if err := s.store.q.RetryComment(r.Context(), c.ID); err != nil {
		return err
	}
	s.notify(artifactKey(a.ID), ownerKey(a.Owner))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// handleHanded records that a research need was sent to the conversation behind the page.
func (s *Server) handleHanded(w http.ResponseWriter, r *http.Request) error {
	a, c, _, err := s.comment(r, roleOwner)
	if err != nil {
		return err
	}
	if !c.Research {
		return errf(409, "not_research", "Comment %d is not a research need.", c.ID)
	}
	if err := s.store.q.SetCommentHanded(r.Context(), c.ID); err != nil {
		return err
	}
	s.notify(artifactKey(a.ID))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) handleInboxAck(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return errf(400, "bad_request", "%v", err)
	}
	if err := s.store.q.MarkDelivered(r.Context(), sharedb.MarkDeliveredParams{ID: req.ID, Owner: viewerOf(r).Name}); err != nil {
		return err
	}
	if c, err := s.store.q.GetCommentByID(r.Context(), req.ID); err == nil {
		s.notify(artifactKey(c.ArtifactID))
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
