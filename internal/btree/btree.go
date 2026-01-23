// internal/btree/btree.go
// Package btree provides a generic B-tree wrapper for catalog indexing.
// This package wraps the google/btree library to provide a type-safe
// ordered map implementation for catalog lookups.
package btree

import (
	"cmp"

	"github.com/google/btree"
)

// Item represents an item that can be stored in a B-tree.
// It wraps a key-value pair where the key is comparable.
type Item[K cmp.Ordered, V any] struct {
	Key   K
	Value V
}

// Less implements btree.LessFunc for Item.
func (a Item[K, V]) Less(b Item[K, V]) bool {
	return a.Key < b.Key
}

// BTree is a generic B-tree wrapper providing ordered key-value storage.
type BTree[K cmp.Ordered, V any] struct {
	tree *btree.BTreeG[Item[K, V]]
}

// New creates a new BTree with the specified degree.
// Degree controls the maximum number of items per node.
// A higher degree means fewer, larger nodes. Typical values are 2-32.
func New[K cmp.Ordered, V any](degree int) *BTree[K, V] {
	lessFunc := func(a, b Item[K, V]) bool {
		return a.Key < b.Key
	}
	return &BTree[K, V]{
		tree: btree.NewG[Item[K, V]](degree, lessFunc),
	}
}

// Insert adds or replaces a key-value pair in the tree.
// Returns the old value if the key existed, along with a boolean indicating
// whether an old value was replaced.
func (t *BTree[K, V]) Insert(key K, value V) (V, bool) {
	item := Item[K, V]{Key: key, Value: value}
	old, replaced := t.tree.ReplaceOrInsert(item)
	if replaced {
		return old.Value, true
	}
	var zero V
	return zero, false
}

// Get retrieves a value by key.
// Returns the value and true if found, or zero value and false if not found.
func (t *BTree[K, V]) Get(key K) (V, bool) {
	item, found := t.tree.Get(Item[K, V]{Key: key})
	if found {
		return item.Value, true
	}
	var zero V
	return zero, false
}

// Delete removes a key from the tree.
// Returns the deleted value and true if the key existed.
func (t *BTree[K, V]) Delete(key K) (V, bool) {
	item, found := t.tree.Delete(Item[K, V]{Key: key})
	if found {
		return item.Value, true
	}
	var zero V
	return zero, false
}

// Has checks if a key exists in the tree.
func (t *BTree[K, V]) Has(key K) bool {
	_, found := t.tree.Get(Item[K, V]{Key: key})
	return found
}

// Len returns the number of items in the tree.
func (t *BTree[K, V]) Len() int {
	return t.tree.Len()
}

// Ascend iterates over all items in ascending key order.
// The iterator function should return true to continue iteration,
// or false to stop.
func (t *BTree[K, V]) Ascend(iterator func(key K, value V) bool) {
	t.tree.Ascend(func(item Item[K, V]) bool {
		return iterator(item.Key, item.Value)
	})
}

// AscendRange iterates over items with keys in [greaterOrEqual, lessThan).
func (t *BTree[K, V]) AscendRange(greaterOrEqual, lessThan K, iterator func(key K, value V) bool) {
	t.tree.AscendRange(
		Item[K, V]{Key: greaterOrEqual},
		Item[K, V]{Key: lessThan},
		func(item Item[K, V]) bool {
			return iterator(item.Key, item.Value)
		},
	)
}

// AscendGreaterOrEqual iterates over items with keys >= pivot.
func (t *BTree[K, V]) AscendGreaterOrEqual(pivot K, iterator func(key K, value V) bool) {
	t.tree.AscendGreaterOrEqual(Item[K, V]{Key: pivot}, func(item Item[K, V]) bool {
		return iterator(item.Key, item.Value)
	})
}

// Descend iterates over all items in descending key order.
func (t *BTree[K, V]) Descend(iterator func(key K, value V) bool) {
	t.tree.Descend(func(item Item[K, V]) bool {
		return iterator(item.Key, item.Value)
	})
}

// Clear removes all items from the tree.
func (t *BTree[K, V]) Clear() {
	t.tree.Clear(false)
}
