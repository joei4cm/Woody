package workflow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"time"
)

// The caller must durably record Running before entering. If the app dies
// between a POST and the receipt, do not issue another paid request.
type Media interface {
	Submit(context.Context, string, string, []byte) (Job, error)
	Result(context.Context, Job) ([]byte, error)
}

func digest(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}
func (s *Step) publish(dir *os.Root, ext string, b []byte) (string, error) {
	s.Digest = digest(b)
	switch ext {
	case ".md", ".ics":
		return Save(dir, ext, b)
	case ".png":
		if len(b) == 0 || len(b) > MaxPNG {
			return "", ErrOutput
		}
	case ".mp4":
		if len(b) > MaxMP4 || !completeMP4(b) {
			return "", ErrOutput
		}
	default:
		return "", ErrOutput
	}
	name := filename(ext)
	return name, write(dir, name, b)
}

func execute(ctx context.Context, dir *os.Root, r *Routine, i int, engine Media, checkpoint func() error) (string, error) {
	s := &r.Steps[i]
	var model, prompt, ext string
	var frame []byte
	for _, id := range s.Inputs {
		if id < 0 || id >= i || r.Steps[id].Output == "" {
			return "", ErrPlan
		}
	}
	switch s.Tool {
	case "md":
		return s.publish(dir, ".md", []byte(s.Text))
	case "ics":
		events, line := Agenda(s.Text)
		if line != 0 {
			return "", ErrPlan
		}
		return s.publish(dir, ".ics", Calendar(events, time.Now()))
	case "shot":
		model, prompt, ext = r.Image, s.Text, ".png"
		if s.Pending == nil && s.Sampling.UsesFrame() {
			b, err := s.Reference.Read(dir)
			if err != nil {
				return "", err
			}
			frame = b
		}
	case "video":
		model, prompt, ext = s.Model, s.Text, ".mp4"
		if !r.Wired {
			model = r.Video
		}
		if VideoProfile(model).TextOnly && len(s.Inputs) == 0 {
			break
		}
		if len(s.Inputs) != 1 || r.Steps[s.Inputs[0]].Tool != "shot" {
			return "", ErrPlan
		}
		if s.Pending == nil {
			b, err := Read(dir, r.Steps[s.Inputs[0]].Output)
			if err != nil {
				return "", err
			}
			if digest(b) != r.Steps[s.Inputs[0]].Digest {
				return "", ErrOutput
			}
			frame = b
		}
	case "join":
		var files []Step
		for _, idx := range s.Inputs {
			if r.Steps[idx].Tool != "video" {
				return "", ErrPlan
			}
			files = append(files, r.Steps[idx])
		}
		return s.assembleAspect(ctx, dir, files, r.Aspect)
	default:
		return "", ErrPlan
	}
	if IsCloud(model) {
		e, ok := engine.(Engine)
		if !ok || !r.CloudApproved || !r.Wired {
			return "", ErrPlan
		}
		data, err := e.cloud.generate(ctx, s, model, prompt, frame, r.Aspect, checkpoint)
		if err != nil {
			return "", err
		}
		return s.publish(dir, ext, data)
	}
	if s.Pending == nil {
		e, live := engine.(Engine)
		ws := e.openStream(ctx)
		if ws != nil {
			defer ws.Close()
			engine = e
		}
		var job Job
		var err error
		if e, ok := engine.(interface {
			SubmitSample(context.Context, string, string, []byte, Sampling, string) (Job, error)
		}); ok {
			job, err = e.SubmitSample(ctx, model, prompt, frame, s.Sampling, r.Aspect)
		} else if r.Aspect == "" && s.Sampling == (Sampling{}) {
			job, err = engine.Submit(ctx, model, prompt, frame)
		} else {
			return "", ErrPlan
		}
		if err != nil {
			return "", err
		}
		s.Pending = &job
		if err := checkpoint(); err != nil {
			return "", ErrStore
		}
		if live && e.update != nil {
			e.update(Progress{ID: job.ID})
			if ws != nil {
				defer e.listen(ctx, ws, job.ID)()
			}
		}
	}
	if s.Pending.Video != (s.Tool == "video") {
		return "", ErrPlan
	}
	for delay := time.Second; ; delay = min(10*time.Second, delay*2) {
		data, err := engine.Result(ctx, *s.Pending)
		// An explicit failure can only be submitted again after the
		// user reconciles the queue. Keep receipts for transport errors.
		if errors.Is(err, errRejected) {
			s.Pending = nil
		}
		if err != nil {
			return "", err
		}
		if data != nil {
			return s.publish(dir, ext, data)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(delay):
		}
	}
}

func Run(ctx context.Context, dir *os.Root, r *Routine, engine Media, save func(Routine) error) error {
	return RunCached(ctx, dir, r, engine, Cache{}, save)
}

func RunCached(ctx context.Context, dir *os.Root, r *Routine, engine Media, cache Cache, save func(Routine) error) error {
	if r.State != Running || len(r.Steps) == 0 || len(r.Steps) > MaxIdeas*2+1 {
		return ErrPlan
	}
	models := modelVersions{engine: engine}
	checkpoint := func() error { return save(*r) }
	for i := r.Cursor(); i < len(r.Steps); i++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !cache.reuse(ctx, dir, r, i, &models) {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			name, err := execute(ctx, dir, r, i, engine, checkpoint)
			if err != nil {
				return err
			}
			r.Steps[i].Output = name
			r.Steps[i].Pending = nil
			if r.CacheScope != "" {
				s := &r.Steps[i]
				s.CacheResult.Created = time.Now().UTC()
				s.CacheResult.Name, s.CacheResult.Digest, s.CacheResult.Owner = s.Output, s.Digest, r.CacheOwner
				if st, err := dir.Lstat(name); err == nil {
					s.CacheResult.Bytes = st.Size()
				}
			}
		}
		if err := checkpoint(); err != nil {
			return errors.Join(ErrStore, err)
		}
	}
	return nil
}
