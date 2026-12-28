package literals

// Set marks an array literal optimized for membership tests. Unlike a user
// map, it must still compare values using array equality when key types differ.
type Set[T int | string] map[T]struct{}
