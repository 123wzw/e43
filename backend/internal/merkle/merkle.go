package merkle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
)

type Node struct {
	Hash  string `json:"hash"`
	Left  *Node  `json:"left,omitempty"`
	Right *Node  `json:"right,omitempty"`
}

type MerkleTree struct {
	Root      *Node    `json:"root"`
	Data      []string `json:"-"`
	LeafNodes []*Node  `json:"leaves"`
}

type DiffResult struct {
	Index int    `json:"index"`
	Left  string `json:"left_hash"`
	Right string `json:"right_hash"`
}

func NewMerkleTree(data []string) *MerkleTree {
	if len(data) == 0 {
		return &MerkleTree{
			Root: &Node{Hash: emptyHash()},
		}
	}

	leaves := make([]*Node, len(data))
	for i, d := range data {
		leaves[i] = &Node{Hash: hashData(d)}
	}

	tree := &MerkleTree{
		Data:      data,
		LeafNodes: leaves,
	}

	tree.Root = buildTree(leaves)
	return tree
}

func buildTree(nodes []*Node) *Node {
	if len(nodes) == 1 {
		return nodes[0]
	}

	var level []*Node
	for i := 0; i < len(nodes); i += 2 {
		var left, right *Node
		left = nodes[i]
		if i+1 < len(nodes) {
			right = nodes[i+1]
		} else {
			right = nodes[i]
		}

		combined := left.Hash + right.Hash
		parent := &Node{
			Hash:  hashData(combined),
			Left:  left,
			Right: right,
		}
		level = append(level, parent)
	}

	return buildTree(level)
}

func emptyHash() string {
	h := sha256.Sum256([]byte(""))
	return hex.EncodeToString(h[:])
}

func hashData(data string) string {
	h := sha256.Sum256([]byte(data))
	return hex.EncodeToString(h[:])
}

func (t *MerkleTree) RootHash() string {
	if t.Root == nil {
		return emptyHash()
	}
	return t.Root.Hash
}

func (t *MerkleTree) Verify() bool {
	if t.Root == nil || len(t.LeafNodes) == 0 {
		return true
	}

	root := buildTree(t.LeafNodes)
	return root.Hash == t.Root.Hash
}

func (t *MerkleTree) VerifyData(data string, index int) bool {
	if index < 0 || index >= len(t.LeafNodes) {
		return false
	}
	return hashData(data) == t.LeafNodes[index].Hash
}

func (t *MerkleTree) GetProof(index int) ([]string, []bool, error) {
	if index < 0 || index >= len(t.LeafNodes) {
		return nil, nil, fmt.Errorf("index out of bounds")
	}

	var proof []string
	var isLeft []bool

	currentLevel := t.LeafNodes
	for len(currentLevel) > 1 {
		siblingIndex := index ^ 1
		if siblingIndex < len(currentLevel) {
			proof = append(proof, currentLevel[siblingIndex].Hash)
			isLeft = append(isLeft, index%2 == 1)
		}
		index = index / 2

		var nextLevel []*Node
		for i := 0; i < len(currentLevel); i += 2 {
			left := currentLevel[i]
			right := left
			if i+1 < len(currentLevel) {
				right = currentLevel[i+1]
			}
			combined := left.Hash + right.Hash
			nextLevel = append(nextLevel, &Node{Hash: hashData(combined)})
		}
		currentLevel = nextLevel
	}

	return proof, isLeft, nil
}

func VerifyProof(data string, proof []string, isLeft []bool, rootHash string) bool {
	currentHash := hashData(data)
	for i, siblingHash := range proof {
		if isLeft[i] {
			currentHash = hashData(siblingHash + currentHash)
		} else {
			currentHash = hashData(currentHash + siblingHash)
		}
	}
	return currentHash == rootHash
}

func (t *MerkleTree) Compare(other *MerkleTree) []DiffResult {
	var diffs []DiffResult
	compareNodes(t.Root, other.Root, 0, &diffs)
	return diffs
}

func compareNodes(left, right *Node, level int, diffs *[]DiffResult) {
	if left == nil && right == nil {
		return
	}
	if left == nil || right == nil || left.Hash != right.Hash {
		if (left == nil || left.Left == nil) && (right == nil || right.Left == nil) {
			return
		}
		if left != nil && left.Left == nil && right != nil && right.Left == nil {
			*diffs = append(*diffs, DiffResult{
				Index: level,
				Left:  left.Hash,
				Right: right.Hash,
			})
			return
		}

		var leftLeft, leftRight, rightLeft, rightRight *Node
		if left != nil {
			leftLeft = left.Left
			leftRight = left.Right
		}
		if right != nil {
			rightLeft = right.Left
			rightRight = right.Right
		}

		compareNodes(leftLeft, rightLeft, level*2, diffs)
		compareNodes(leftRight, rightRight, level*2+1, diffs)
	}
}

func (t *MerkleTree) FindDifferences(other *MerkleTree) []int {
	if t.RootHash() == other.RootHash() {
		return nil
	}

	minLen := len(t.LeafNodes)
	if len(other.LeafNodes) < minLen {
		minLen = len(other.LeafNodes)
	}

	var diffs []int
	for i := 0; i < minLen; i++ {
		if t.LeafNodes[i].Hash != other.LeafNodes[i].Hash {
			diffs = append(diffs, i)
		}
	}

	if len(t.LeafNodes) != len(other.LeafNodes) {
		for i := minLen; i < len(t.LeafNodes); i++ {
			diffs = append(diffs, i)
		}
		for i := minLen; i < len(other.LeafNodes); i++ {
			diffs = append(diffs, i)
		}
	}

	sort.Ints(diffs)
	return diffs
}

func (t *MerkleTree) ToJSON() string {
	data, _ := json.MarshalIndent(t, "", "  ")
	return string(data)
}

func (t *MerkleTree) GetLeafCount() int {
	return len(t.LeafNodes)
}

func (t *MerkleTree) GetLeafHash(index int) (string, error) {
	if index < 0 || index >= len(t.LeafNodes) {
		return "", fmt.Errorf("index out of bounds")
	}
	return t.LeafNodes[index].Hash, nil
}
