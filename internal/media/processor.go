package media

import (
	"context"
	"log/slog"
	"sync"
)

// AlbumEnqueuer schedules background media indexing for an album directory.
// Enqueue must never block on thumbnail generation.
type AlbumEnqueuer interface {
	Enqueue(directory string)
}

// Processor is an in-memory background worker that generates thumbnails and
// JSON manifests after albums are saved or media changes. Jobs are deduplicated
// while pending, and a directory is queued once more if it changes while being
// processed.
type Processor struct {
	service     *Service
	thumbnailer Thumbnailer
	logger      *slog.Logger

	mu      sync.Mutex
	cond    *sync.Cond
	queue   []string
	queued  map[string]bool
	running map[string]bool
	rerun   map[string]bool
	started bool
	closed  bool
}

func NewProcessor(service *Service, thumbnailer Thumbnailer, logger *slog.Logger) *Processor {
	if logger == nil {
		logger = slog.Default()
	}
	processor := &Processor{
		service:     service,
		thumbnailer: thumbnailer,
		logger:      logger,
		queued:      map[string]bool{},
		running:     map[string]bool{},
		rerun:       map[string]bool{},
	}
	processor.cond = sync.NewCond(&processor.mu)
	return processor
}

// Start launches the background worker. It may be called once; jobs enqueued
// before Start are kept in the queue.
func (p *Processor) Start(ctx context.Context) {
	if p == nil {
		return
	}
	p.mu.Lock()
	if p.started {
		p.mu.Unlock()
		return
	}
	p.started = true
	p.mu.Unlock()

	go func() {
		<-ctx.Done()
		p.mu.Lock()
		p.closed = true
		p.cond.Broadcast()
		p.mu.Unlock()
	}()
	go p.run()
}

func (p *Processor) run() {
	for {
		p.mu.Lock()
		for len(p.queue) == 0 && !p.closed {
			p.cond.Wait()
		}
		if len(p.queue) == 0 && p.closed {
			p.mu.Unlock()
			return
		}
		directory := p.queue[0]
		p.queue = p.queue[1:]
		p.running[directory] = true
		p.mu.Unlock()

		if err := p.ProcessAlbum(context.Background(), directory); err != nil {
			p.logger.Error("Media-album thumbnails en manifest verwerken mislukt", slog.String("directory", directory), slog.Any("err", err))
		} else {
			p.logger.Info("Media-album thumbnails en manifest bijgewerkt", slog.String("directory", directory))
		}

		p.mu.Lock()
		delete(p.running, directory)
		if p.rerun[directory] && !p.closed {
			delete(p.rerun, directory)
			p.queue = append(p.queue, directory)
			p.cond.Signal()
		} else {
			delete(p.rerun, directory)
			delete(p.queued, directory)
		}
		p.mu.Unlock()
	}
}

// Enqueue schedules a directory for background processing and returns
// immediately.
func (p *Processor) Enqueue(directory string) {
	if p == nil || p.service == nil {
		return
	}
	rel, err := p.service.NormalizeDirectory(directory)
	if err != nil {
		p.logger.Warn("Ongeldige mediamap voor achtergrondverwerking", slog.String("directory", directory), slog.Any("err", err))
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	if p.queued[rel] {
		if p.running[rel] {
			p.rerun[rel] = true
		}
		return
	}
	p.queued[rel] = true
	p.queue = append(p.queue, rel)
	p.cond.Signal()
}

// ProcessAlbum runs the thumbnail and manifest routine synchronously. The
// worker calls this method per queued directory.
func (p *Processor) ProcessAlbum(ctx context.Context, directory string) error {
	rel, err := p.service.NormalizeDirectory(directory)
	if err != nil {
		return err
	}
	return p.service.ProcessAlbumIndex(ctx, rel, p.thumbnailer)
}
