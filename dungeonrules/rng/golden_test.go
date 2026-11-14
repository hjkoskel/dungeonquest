package rng

// Frozen reference output of the generator (see TestGoldenSequence).
var goldenUint64 = []uint64{0x15780b2e0c2ec716, 0x6104d9866d113a7e, 0xae17533239e499a1}
var goldenIntN = []int{0, 2, 4, 5, 5, 4, 4, 5, 4, 3}

const goldenDerive uint64 = 0xff9a207b61b14be3
