package mapdata

import (
	"container/heap"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"vr-route-assistant/internal/geo"
)

// Landmark represents a recognizable roadside POI or traffic hazard in metric plane coordinates.
type Landmark struct {
	Kind   string  `json:"kind"`   // "fuel", "rest", "service", "toll", "border", "garage", "dealer", "port", "viewpoint", "railcrossing"
	Sprite string  `json:"sprite"` // raw extractor sprite
	X      float64 `json:"x"`      // plane meters
	Y      float64 `json:"y"`      // plane meters
}

// Route holds a calculated road-graph path with road types along the flat path.
type Route struct {
	Destination string    `json:"destination"`
	DistanceKm  float64   `json:"distanceKm"`
	Path        []float64 `json:"path"`      // flat [x0, y0, x1, y1, ...] in plane meters
	RoadTypes   []string  `json:"roadTypes"` // roadType per vertex pair (len = len(Path)/2 - 1)
	NodeCount   int       `json:"nodeCount"`
}

type City struct {
	Token         string  `json:"token"`
	Name          string  `json:"name"`
	NameLocalized string  `json:"nameLocalized"`
	X             float64 `json:"x"`
	Y             float64 `json:"y"`
}

// CitySummary is a lightweight city entry exposed to the UI destination picker.
type CitySummary struct {
	Token string `json:"token"`
	Name  string `json:"name"`
}

// Cities returns a sorted list of all loaded cities for the manual destination picker.
func (s *Store) Cities() []CitySummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.status.State != "ready" {
		return nil
	}
	out := make([]CitySummary, 0, len(s.cities))
	for _, c := range s.cities {
		if _, ok := s.cityNodes[strings.ToLower(c.Token)]; !ok {
			continue
		}
		out = append(out, CitySummary{Token: c.Token, Name: c.DisplayName()})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func (c City) DisplayName() string {
	if c.NameLocalized != "" {
		return c.NameLocalized
	}
	if c.Name != "" {
		return c.Name
	}
	return c.Token
}

type Node struct {
	UID string  `json:"uid"`
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
}

type edge struct {
	nodeUID   uint64
	distance  float64
	direction uint8 // 0 = forward, 1 = backward
}

type adjacency struct {
	forward  []edge
	backward []edge
}

type roadSeg struct {
	coords   []float64
	roadType string
}

type cellKey struct{ cx, cy int }

type Status struct {
	State         string `json:"state"` // "idle", "loading", "ready", "error"
	DataDir       string `json:"dataDir"`
	CityCount     int    `json:"cityCount"`
	NodeCount     int    `json:"nodeCount"`
	LandmarkCount int    `json:"landmarkCount"`
	Error         string `json:"error,omitempty"`
}

// Store holds the loaded ETS2 map graph, road segment geometry, and spatial landmark index.
type Store struct {
	mu            sync.RWMutex
	status        Status
	cities        []City
	cityByToken   map[string]City
	cityByName    map[string]City
	cityNodes     map[string]uint64
	nodes         map[uint64]Node
	graph         map[uint64]adjacency
	segments      map[string]roadSeg
	landmarkCells map[cellKey][]Landmark
}

func NewStore() *Store {
	return &Store{
		status: Status{State: "idle"},
	}
}

func (s *Store) Status() Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status
}

func (s *Store) Ready() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status.State == "ready"
}

// DiscoverDataDir finds a valid map-data directory automatically.
func DiscoverDataDir(configured string) string {
	candidates := []string{}
	if configured != "" {
		candidates = append(candidates, configured)
	}
	if env := os.Getenv("VRVOICEASSISTANT_MAP_DATA"); env != "" {
		candidates = append(candidates, env)
	}
	candidates = append(candidates,
		"map-data",
		filepath.Join("..", "map-data"),
	)
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "map-data"),
			filepath.Join(dir, "..", "map-data"),
		)
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if hasMapFiles(c) {
			if abs, err := filepath.Abs(c); err == nil {
				return abs
			}
			return c
		}
	}
	return ""
}

func hasMapFiles(dir string) bool {
	for _, name := range []string{"ets2.geojson", "europe-nodes.json", "europe-graph.json"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			return false
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "europe-cities.json")); err == nil {
		return true
	}
	if _, err := os.Stat(filepath.Join(dir, "parsed", "europe-cities.json")); err == nil {
		return true
	}
	return false
}

// LoadAsync loads the map corpus in a background goroutine so the UI opens immediately.
func (s *Store) LoadAsync(dataDir string) {
	go func() {
		if err := s.Load(dataDir); err != nil {
			s.mu.Lock()
			s.status = Status{State: "error", DataDir: dataDir, Error: err.Error()}
			s.mu.Unlock()
		}
	}()
}

// Load parses cities, nodes, graph, and streams ets2.geojson for road geometry and landmarks.
func (s *Store) Load(dataDir string) error {
	if dataDir == "" {
		s.mu.Lock()
		s.status = Status{State: "error", Error: "map data folder not found (map-data)"}
		s.mu.Unlock()
		return errors.New("map data folder not found")
	}
	s.mu.Lock()
	s.status = Status{State: "loading", DataDir: dataDir}
	s.mu.Unlock()

	citiesPath := filepath.Join(dataDir, "europe-cities.json")
	if _, err := os.Stat(citiesPath); err != nil {
		citiesPath = filepath.Join(dataDir, "parsed", "europe-cities.json")
	}
	cities, err := loadCities(citiesPath)
	if err != nil {
		return fmt.Errorf("load cities: %w", err)
	}

	nodes, err := loadNodes(filepath.Join(dataDir, "europe-nodes.json"))
	if err != nil {
		return fmt.Errorf("load nodes: %w", err)
	}

	graph, err := loadGraph(filepath.Join(dataDir, "europe-graph.json"))
	if err != nil {
		return fmt.Errorf("load graph: %w", err)
	}

	segments, landmarkCells, landmarkCount, err := streamGeoJSON(filepath.Join(dataDir, "ets2.geojson"))
	if err != nil {
		return fmt.Errorf("stream geojson: %w", err)
	}

	// Build city lookups and snap each city to its nearest routable graph node.
	cityByToken := make(map[string]City, len(cities))
	cityByName := make(map[string]City, len(cities))
	cityNodes := make(map[string]uint64, len(cities))

	graphUIDs := make([]uint64, 0, len(graph))
	for uid := range graph {
		if _, ok := nodes[uid]; ok {
			graphUIDs = append(graphUIDs, uid)
		}
	}

	for _, c := range cities {
		tok := strings.ToLower(c.Token)
		cityByToken[tok] = c
		cityByName[strings.ToLower(c.DisplayName())] = c
		if c.Name != "" {
			cityByName[strings.ToLower(c.Name)] = c
		}
		var bestUID uint64
		bestDist := math.Inf(1)
		for _, uid := range graphUIDs {
			n := nodes[uid]
			d := math.Hypot(n.X-c.X, n.Y-c.Y)
			if d < bestDist {
				bestDist = d
				bestUID = uid
			}
		}
		if bestUID != 0 {
			cityNodes[tok] = bestUID
		}
	}

	s.mu.Lock()
	s.cities = cities
	s.cityByToken = cityByToken
	s.cityByName = cityByName
	s.cityNodes = cityNodes
	s.nodes = nodes
	s.graph = graph
	s.segments = segments
	s.landmarkCells = landmarkCells
	s.status = Status{
		State:         "ready",
		DataDir:       dataDir,
		CityCount:     len(cities),
		NodeCount:     len(graph),
		LandmarkCount: landmarkCount,
	}
	s.mu.Unlock()
	return nil
}

func loadCities(path string) ([]City, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var cities []City
	if err := json.NewDecoder(f).Decode(&cities); err != nil {
		return nil, err
	}
	return cities, nil
}

func loadNodes(path string) (map[uint64]Node, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('[') {
		return nil, errors.New("expected JSON array in europe-nodes.json")
	}
	out := make(map[uint64]Node, 500_000)
	for dec.More() {
		var n Node
		if err := dec.Decode(&n); err != nil {
			return nil, err
		}
		uid, err := strconv.ParseUint(n.UID, 16, 64)
		if err != nil {
			continue
		}
		out[uid] = n
	}
	return out, nil
}

type rawNeighbor struct {
	NodeUID   string  `json:"nodeUid"`
	Distance  float64 `json:"distance"`
	Direction string  `json:"direction"`
}

type rawNeighbors struct {
	Forward  []rawNeighbor `json:"forward"`
	Backward []rawNeighbor `json:"backward"`
}

func loadGraph(path string) (map[uint64]adjacency, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	// Expect { "graph": [ [ "uid", { "forward": [...], "backward": [...] } ], ... ] }
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, errors.New("expected JSON object in europe-graph.json")
	}
	out := make(map[uint64]adjacency, 200_000)
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := keyTok.(string)
		if key != "graph" {
			var skip json.RawMessage
			_ = dec.Decode(&skip)
			continue
		}
		if tok, err := dec.Token(); err != nil || tok != json.Delim('[') {
			return nil, errors.New("expected array for graph field")
		}
		for dec.More() {
			var pair [2]json.RawMessage
			if err := dec.Decode(&pair); err != nil {
				return nil, err
			}
			var uidHex string
			if err := json.Unmarshal(pair[0], &uidHex); err != nil {
				continue
			}
			uid, err := strconv.ParseUint(uidHex, 16, 64)
			if err != nil {
				continue
			}
			var nb rawNeighbors
			if err := json.Unmarshal(pair[1], &nb); err != nil {
				continue
			}
			adj := adjacency{
				forward:  convertEdges(nb.Forward),
				backward: convertEdges(nb.Backward),
			}
			out[uid] = adj
		}
		_, _ = dec.Token() // closing ']'
	}
	return out, nil
}

func convertEdges(raw []rawNeighbor) []edge {
	if len(raw) == 0 {
		return nil
	}
	out := make([]edge, 0, len(raw))
	for _, r := range raw {
		uid, err := strconv.ParseUint(r.NodeUID, 16, 64)
		if err != nil {
			continue
		}
		var dir uint8
		if r.Direction == "backward" {
			dir = 1
		}
		out = append(out, edge{nodeUID: uid, distance: r.Distance, direction: dir})
	}
	return out
}

func landmarkKind(featureType, sprite string) string {
	if featureType == "traffic" {
		if sprite == "railcrossing" {
			return "railcrossing"
		}
		return ""
	}
	if featureType != "poi" {
		return ""
	}
	switch sprite {
	case "gas_ico":
		return "fuel"
	case "parking_ico":
		return "rest"
	case "service_ico":
		return "service"
	case "toll_ico":
		return "toll"
	case "border_ico":
		return "border"
	case "garage_large_ico":
		return "garage"
	case "dealer_ico":
		return "dealer"
	case "port_overlay":
		return "port"
	case "viewpoint":
		return "viewpoint"
	default:
		return ""
	}
}

type geoFeature struct {
	Properties struct {
		Type         string `json:"type"`
		RoadType     string `json:"roadType"`
		StartNodeUID string `json:"startNodeUid"`
		EndNodeUID   string `json:"endNodeUid"`
		Sprite       string `json:"sprite"`
	} `json:"properties"`
	Geometry struct {
		Type        string          `json:"type"`
		Coordinates json.RawMessage `json:"coordinates"`
	} `json:"geometry"`
}

func streamGeoJSON(path string) (map[string]roadSeg, map[cellKey][]Landmark, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, 0, err
	}
	defer f.Close()

	dec := json.NewDecoder(f)
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, nil, 0, errors.New("expected JSON object in ets2.geojson")
	}

	segments := make(map[string]roadSeg, 250_000)
	landmarkCells := make(map[cellKey][]Landmark, 4_000)
	landmarkCount := 0

	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, nil, 0, err
		}
		key, _ := keyTok.(string)
		if key != "features" {
			var skip json.RawMessage
			_ = dec.Decode(&skip)
			continue
		}
		if tok, err := dec.Token(); err != nil || tok != json.Delim('[') {
			return nil, nil, 0, errors.New("expected features array in ets2.geojson")
		}
		for dec.More() {
			var feat geoFeature
			if err := dec.Decode(&feat); err != nil {
				return nil, nil, 0, err
			}
			pt := feat.Properties.Type
			switch pt {
			case "road":
				if feat.Geometry.Type != "LineString" || feat.Properties.StartNodeUID == "" || feat.Properties.EndNodeUID == "" {
					continue
				}
				segKey := feat.Properties.StartNodeUID + ">" + feat.Properties.EndNodeUID
				if _, exists := segments[segKey]; exists {
					continue
				}
				var coords [][2]float64
				if err := json.Unmarshal(feat.Geometry.Coordinates, &coords); err != nil || len(coords) < 2 {
					continue
				}
				flat := make([]float64, 0, len(coords)*2)
				for _, c := range coords {
					x, y := geo.LonLatToPlane(c[0], c[1])
					flat = append(flat, geo.Round1(x), geo.Round1(y))
				}
				rt := feat.Properties.RoadType
				if rt == "" {
					rt = "local"
				}
				segments[segKey] = roadSeg{coords: flat, roadType: rt}

			case "poi", "traffic":
				if feat.Geometry.Type != "Point" {
					continue
				}
				kind := landmarkKind(pt, feat.Properties.Sprite)
				if kind == "" {
					continue
				}
				var ptCoord [2]float64
				if err := json.Unmarshal(feat.Geometry.Coordinates, &ptCoord); err != nil {
					continue
				}
				x, y := geo.LonLatToPlane(ptCoord[0], ptCoord[1])
				lm := Landmark{
					Kind:   kind,
					Sprite: feat.Properties.Sprite,
					X:      geo.Round1(x),
					Y:      geo.Round1(y),
				}
				ck := cellKey{
					cx: int(math.Floor(x / geo.MapCellSize)),
					cy: int(math.Floor(y / geo.MapCellSize)),
				}
				landmarkCells[ck] = append(landmarkCells[ck], lm)
				landmarkCount++
			}
		}
		_, _ = dec.Token() // closing ']'
	}
	return segments, landmarkCells, landmarkCount, nil
}

// QueryLandmarksNear returns all landmarks within radiusMeters of (px, py) in plane meters.
func (s *Store) QueryLandmarksNear(px, py, radiusMeters float64) []Landmark {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.status.State != "ready" {
		return nil
	}
	x0 := int(math.Floor((px - radiusMeters) / geo.MapCellSize))
	x1 := int(math.Floor((px + radiusMeters) / geo.MapCellSize))
	y0 := int(math.Floor((py - radiusMeters) / geo.MapCellSize))
	y1 := int(math.Floor((py + radiusMeters) / geo.MapCellSize))
	rSq := radiusMeters * radiusMeters
	var out []Landmark
	for cx := x0; cx <= x1; cx++ {
		for cy := y0; cy <= y1; cy++ {
			for _, lm := range s.landmarkCells[cellKey{cx, cy}] {
				dx := lm.X - px
				dy := lm.Y - py
				if dx*dx+dy*dy <= rSq {
					out = append(out, lm)
				}
			}
		}
	}
	return out
}

// QueryLandmarksAlong returns deduplicated landmarks within maxLateralMeters of any sampled point along path.
func (s *Store) QueryLandmarksAlong(path []float64, startMeters, endMeters, maxLateralMeters float64) []Landmark {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.status.State != "ready" || len(path) < 4 {
		return nil
	}
	seen := make(map[Landmark]struct{})
	var out []Landmark
	cellPad := maxLateralMeters + 100
	for d := startMeters; d <= endMeters; d += 120 {
		pose, ok := geo.PointAtDistance(path, d)
		if !ok {
			continue
		}
		x0 := int(math.Floor((pose.X - cellPad) / geo.MapCellSize))
		x1 := int(math.Floor((pose.X + cellPad) / geo.MapCellSize))
		y0 := int(math.Floor((pose.Y - cellPad) / geo.MapCellSize))
		y1 := int(math.Floor((pose.Y + cellPad) / geo.MapCellSize))
		for cx := x0; cx <= x1; cx++ {
			for cy := y0; cy <= y1; cy++ {
				for _, lm := range s.landmarkCells[cellKey{cx, cy}] {
					if _, dup := seen[lm]; dup {
						continue
					}
					if math.Hypot(lm.X-pose.X, lm.Y-pose.Y) <= cellPad {
						seen[lm] = struct{}{}
						out = append(out, lm)
					}
				}
			}
		}
	}
	return out
}

// ResolveCity finds a city token/name and its snapped graph node UID.
func (s *Store) ResolveCity(nameOrToken string) (City, uint64, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.status.State != "ready" || nameOrToken == "" {
		return City{}, 0, false
	}
	key := strings.ToLower(strings.TrimSpace(nameOrToken))
	c, ok := s.cityByToken[key]
	if !ok {
		c, ok = s.cityByName[key]
	}
	if !ok {
		return City{}, 0, false
	}
	uid, ok := s.cityNodes[strings.ToLower(c.Token)]
	return c, uid, ok
}

// RouteToCity computes a directed shortest-path route from game (x, z) to the given city.
func (s *Store) RouteToCity(gameX, gameZ float64, cityNameOrToken string) (*Route, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.status.State != "ready" {
		return nil, errors.New("map data not ready")
	}
	key := strings.ToLower(strings.TrimSpace(cityNameOrToken))
	city, ok := s.cityByToken[key]
	if !ok {
		city, ok = s.cityByName[key]
	}
	if !ok {
		return nil, fmt.Errorf("unknown destination city: %s", cityNameOrToken)
	}
	goalUID, ok := s.cityNodes[strings.ToLower(city.Token)]
	if !ok {
		return nil, fmt.Errorf("no graph node for city: %s", city.DisplayName())
	}
	startUID, ok := s.nearestNodeLocked(gameX, gameZ, 8_000)
	if !ok {
		return nil, errors.New("no road graph node within 8 km of truck")
	}

	nodeSeq, distM, ok := shortestPath(startUID, goalUID, s.graph, s.nodes)
	if !ok {
		return nil, fmt.Errorf("no route found to %s", city.DisplayName())
	}

	path := make([]float64, 0, len(nodeSeq)*4)
	roadTypes := make([]string, 0, len(nodeSeq)*2)
	sx, sy := geo.GameToPlane(gameX, gameZ)
	pushPoint := func(x, y float64, rt string) {
		n := len(path)
		if n >= 2 && math.Abs(path[n-2]-x) < 0.05 && math.Abs(path[n-1]-y) < 0.05 {
			return
		}
		if n >= 2 {
			roadTypes = append(roadTypes, rt)
		}
		path = append(path, x, y)
	}

	pushPoint(geo.Round1(sx), geo.Round1(sy), "local")
	for i := 0; i < len(nodeSeq); i++ {
		cur := nodeSeq[i]
		if i == len(nodeSeq)-1 {
			x, y := geo.GameToPlane(cur.X, cur.Y)
			pushPoint(geo.Round1(x), geo.Round1(y), "local")
			break
		}
		next := nodeSeq[i+1]
		if seg, found := s.segments[cur.UID+">"+next.UID]; found {
			for j := 0; j < len(seg.coords); j += 2 {
				pushPoint(seg.coords[j], seg.coords[j+1], seg.roadType)
			}
		} else if seg, found := s.segments[next.UID+">"+cur.UID]; found {
			for j := len(seg.coords) - 2; j >= 0; j -= 2 {
				pushPoint(seg.coords[j], seg.coords[j+1], seg.roadType)
			}
		} else {
			x, y := geo.GameToPlane(cur.X, cur.Y)
			pushPoint(geo.Round1(x), geo.Round1(y), "local")
		}
	}

	return &Route{
		Destination: city.DisplayName(),
		DistanceKm:  distM / 1000.0,
		Path:        path,
		RoadTypes:   roadTypes,
		NodeCount:   len(nodeSeq),
	}, nil
}

func (s *Store) nearestNodeLocked(gameX, gameZ, maxDist float64) (uint64, bool) {
	var bestUID uint64
	best := maxDist
	for uid := range s.graph {
		n, ok := s.nodes[uid]
		if !ok {
			continue
		}
		d := math.Hypot(n.X-gameX, n.Y-gameZ)
		if d < best {
			best = d
			bestUID = uid
		}
	}
	return bestUID, bestUID != 0
}

type stateKey struct {
	uid uint64
	dir uint8
}

type pqItem struct {
	state stateKey
	cost  float64
}

type minHeap []pqItem

func (h minHeap) Len() int           { return len(h) }
func (h minHeap) Less(i, j int) bool { return h[i].cost < h[j].cost }
func (h minHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *minHeap) Push(x any)        { *h = append(*h, x.(pqItem)) }
func (h *minHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}

func shortestPath(startUID, goalUID uint64, graph map[uint64]adjacency, nodes map[uint64]Node) ([]Node, float64, bool) {
	starts := []stateKey{{startUID, 0}, {startUID, 1}}
	dists := make(map[stateKey]float64, 4096)
	prev := make(map[stateKey]stateKey, 4096)
	pq := &minHeap{}
	heap.Init(pq)
	for _, st := range starts {
		dists[st] = 0
		heap.Push(pq, pqItem{state: st, cost: 0})
	}
	var goal stateKey
	found := false
	for pq.Len() > 0 {
		cur := heap.Pop(pq).(pqItem)
		if cur.cost != dists[cur.state] {
			continue
		}
		if cur.state.uid == goalUID {
			goal = cur.state
			found = true
			break
		}
		adj, ok := graph[cur.state.uid]
		if !ok {
			continue
		}
		var edges []edge
		if cur.state.dir == 0 {
			edges = adj.forward
		} else {
			edges = adj.backward
		}
		for _, e := range edges {
			if _, ok := graph[e.nodeUID]; !ok {
				continue
			}
			if _, ok := nodes[e.nodeUID]; !ok {
				continue
			}
			next := stateKey{e.nodeUID, e.direction}
			nextCost := cur.cost + e.distance
			if old, exists := dists[next]; exists && nextCost >= old {
				continue
			}
			dists[next] = nextCost
			prev[next] = cur.state
			heap.Push(pq, pqItem{state: next, cost: nextCost})
		}
	}
	if !found {
		return nil, 0, false
	}
	var rev []Node
	cur := goal
	for {
		rev = append(rev, nodes[cur.uid])
		p, ok := prev[cur]
		if !ok {
			break
		}
		cur = p
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev, dists[goal], true
}
