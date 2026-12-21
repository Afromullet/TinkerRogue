package rendering

import (
	"game_main/core/common"

	"github.com/bytearena/ecs"
	"github.com/hajimehoshi/ebiten/v2"
)

// RenderingCache provides cached access to renderable entities using ECS Views
// Views are automatically maintained by the ECS library when components are added/removed
type RenderingCache struct {
	// ECS Views (automatically maintained by ECS library)
	RenderablesView *ecs.View // All common.RenderablesTag entities

	// Sprite Batching (for performance optimization)
	spriteBatches map[*ebiten.Image]*QuadBatch // Batches grouped by image
	batchOrder    []*QuadBatch                 // The same batches in the order their images were first seen
}

// NewRenderingCache creates a cache with new ECS Views
// Call this during game initialization
func NewRenderingCache(manager *common.EntityManager) *RenderingCache {
	return &RenderingCache{

		// View is automatically maintained when RenderableComponent added/removed
		RenderablesView: manager.World.CreateView(common.RenderablesTag),

		// Pre-allocate sprite batch map (typical games have 5-20 unique sprite images)
		spriteBatches: make(map[*ebiten.Image]*QuadBatch, 20),
	}
}

// GetOrCreateSpriteBatch returns the batch for an image, creating one if needed
func (rc *RenderingCache) GetOrCreateSpriteBatch(image *ebiten.Image) *QuadBatch {
	batch, exists := rc.spriteBatches[image]
	if !exists {
		batch = NewQuadBatch(image, SpriteVerticesBatchSize, SpriteIndicesBatchSize)
		rc.spriteBatches[image] = batch
		rc.batchOrder = append(rc.batchOrder, batch)
	}
	return batch
}

// ClearSpriteBatches resets all sprite batches for the next frame
// Call this at the beginning of each render frame
func (rc *RenderingCache) ClearSpriteBatches() {
	for _, batch := range rc.spriteBatches {
		batch.Reset()
	}
}

// DrawSpriteBatches renders all sprite batches to the screen
// Call this after collecting all sprites for the frame.
// Batches are drawn in a fixed order (first seen first). Ranging over the map
// would change the order every frame, so two sprites on one tile would flicker
// over which is on top.
func (rc *RenderingCache) DrawSpriteBatches(screen *ebiten.Image) {
	for _, batch := range rc.batchOrder {
		batch.Draw(screen)
	}
}
