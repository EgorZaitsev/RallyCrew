package desktop

import (
	"reflect"
	"sort"

	"rallycrew/internal/deskclient"
	"rallycrew/internal/roadbook"
)

type stageBatchCache struct {
	source, groups []roadbook.Group
	limit          int
}

// Keep the room's immutable snapshot intact. Both windows reuse the
// projected slice even when the next packet contains an identical book.
func (s *Stage) readerState(st deskclient.State) deskclient.State {
	limit := s.readerSettings.Limit
	if limit == 0 || len(st.Groups) == 0 {
		return st
	}
	cache := &s.batchCache
	rebuild := limit != cache.limit || len(st.Groups) != len(cache.source)
	if !rebuild && &st.Groups[0] != &cache.source[0] {
		rebuild = !reflect.DeepEqual(st.Groups, cache.source)
	}
	if rebuild {
		cache.groups = roadbook.Batches(st.Groups, limit)
		cache.limit = limit
	}
	cache.source = st.Groups
	st.Groups = cache.groups
	return st
}

func (s *Stage) setBatchLimit(limit int) {
	if limit < 0 || limit > 3 || s.readerSettings.Limit == limit {
		return
	}
	s.readerSettings.Limit = limit
	s.cursor.manual = -1
	s.ribbon = stageRibbonState{}
	s.full = nil
	s.saveReaderSettings()
}

func (s *Stage) sourceGroup(group roadbook.Group) roadbook.Group {
	source := s.state.Groups
	if i := sort.Search(len(source), func(i int) bool { return source[i].Distance > group.Distance }) - 1; i >= 0 {
		group = source[i]
	}
	return group
}

func (s *Stage) showSource(group roadbook.Group) {
	s.showFull(s.sourceGroup(group))
}

func (s *Stage) nextCalls(groups []roadbook.Group, idx int) []roadbook.Group {
	if s.readerSettings.Next == "hide" || idx < 0 || idx >= len(groups) {
		return nil
	}
	preview := roadbook.Preview(groups, idx, s.readerSettings.Limit)
	if len(preview) < 2 {
		return nil
	}
	return preview[1:]
}
