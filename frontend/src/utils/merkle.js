import { sha256 } from 'crypto-js'

class MerkleNode {
  constructor(hash, left = null, right = null) {
    this.hash = hash
    this.left = left
    this.right = right
  }
}

export class MerkleTree {
  constructor(data = []) {
    this.data = data
    this.leafNodes = []
    this.root = null
    this.build()
  }

  build() {
    if (this.data.length === 0) {
      this.root = new MerkleNode(this.hashData(''))
      this.leafNodes = []
      return
    }

    this.leafNodes = this.data.map(d => new MerkleNode(this.hashData(d)))
    this.root = this.buildTree(this.leafNodes)
  }

  buildTree(nodes) {
    if (nodes.length === 1) {
      return nodes[0]
    }

    const level = []
    for (let i = 0; i < nodes.length; i += 2) {
      const left = nodes[i]
      const right = i + 1 < nodes.length ? nodes[i + 1] : nodes[i]
      const combined = left.hash + right.hash
      const parent = new MerkleNode(this.hashData(combined), left, right)
      level.push(parent)
    }

    return this.buildTree(level)
  }

  hashData(data) {
    return sha256(data).toString()
  }

  getRootHash() {
    return this.root ? this.root.hash : this.hashData('')
  }

  verify() {
    if (!this.root || this.leafNodes.length === 0) {
      return true
    }
    const root = this.buildTree(this.leafNodes)
    return root.hash === this.root.hash
  }

  verifyData(data, index) {
    if (index < 0 || index >= this.leafNodes.length) {
      return false
    }
    return this.hashData(data) === this.leafNodes[index].hash
  }

  getProof(index) {
    if (index < 0 || index >= this.leafNodes.length) {
      throw new Error('Index out of bounds')
    }

    const proof = []
    const isLeft = []
    let currentLevel = [...this.leafNodes]
    let currentIndex = index

    while (currentLevel.length > 1) {
      const siblingIndex = currentIndex ^ 1
      if (siblingIndex < currentLevel.length) {
        proof.push(currentLevel[siblingIndex].hash)
        isLeft.push(currentIndex % 2 === 1)
      }
      currentIndex = Math.floor(currentIndex / 2)

      const nextLevel = []
      for (let i = 0; i < currentLevel.length; i += 2) {
        const left = currentLevel[i]
        const right = i + 1 < currentLevel.length ? currentLevel[i + 1] : currentLevel[i]
        const combined = left.hash + right.hash
        nextLevel.push(new MerkleNode(this.hashData(combined)))
      }
      currentLevel = nextLevel
    }

    return { proof, isLeft }
  }

  static verifyProof(data, proof, isLeft, rootHash) {
    const tree = new MerkleTree([])
    let currentHash = tree.hashData(data)
    for (let i = 0; i < proof.length; i++) {
      if (isLeft[i]) {
        currentHash = tree.hashData(proof[i] + currentHash)
      } else {
        currentHash = tree.hashData(currentHash + proof[i])
      }
    }
    return currentHash === rootHash
  }

  findDifferences(other) {
    if (this.getRootHash() === other.getRootHash()) {
      return []
    }

    const minLen = Math.min(this.leafNodes.length, other.leafNodes.length)
    const diffs = []

    for (let i = 0; i < minLen; i++) {
      if (this.leafNodes[i].hash !== other.leafNodes[i].hash) {
        diffs.push(i)
      }
    }

    if (this.leafNodes.length !== other.leafNodes.length) {
      const maxLen = Math.max(this.leafNodes.length, other.leafNodes.length)
      for (let i = minLen; i < maxLen; i++) {
        diffs.push(i)
      }
    }

    return diffs.sort((a, b) => a - b)
  }

  getLeafCount() {
    return this.leafNodes.length
  }

  getLeafHash(index) {
    if (index < 0 || index >= this.leafNodes.length) {
      throw new Error('Index out of bounds')
    }
    return this.leafNodes[index].hash
  }

  toJSON() {
    return JSON.stringify({
      rootHash: this.getRootHash(),
      leafCount: this.leafNodes.length,
      leafHashes: this.leafNodes.map(n => n.hash)
    }, null, 2)
  }
}

export function hashData(data) {
  return sha256(typeof data === 'string' ? data : JSON.stringify(data)).toString()
}

export function hashRow(row) {
  const sorted = {}
  Object.keys(row).sort().forEach(key => {
    sorted[key] = row[key]
  })
  return hashData(JSON.stringify(sorted))
}

export function hashRows(rows) {
  const sortedRows = [...rows].map(row => {
    const sorted = {}
    Object.keys(row).sort().forEach(key => {
      sorted[key] = row[key]
    })
    return sorted
  })
  return hashData(JSON.stringify(sortedRows))
}

export class TableMerkleManager {
  constructor(shardSize = 100) {
    this.shardSize = shardSize
    this.tableInfo = {}
  }

  setShardSize(size) {
    if (size > 0) {
      this.shardSize = size
    }
  }

  computeTableMerkle(tableName, rows) {
    const shards = []
    for (let i = 0; i < rows.length; i += this.shardSize) {
      const end = Math.min(i + this.shardSize, rows.length)
      const shardRows = rows.slice(i, end)
      const shardHash = hashRows(shardRows)
      shards.push({
        shardIndex: Math.floor(i / this.shardSize),
        rows: shardRows,
        hash: shardHash
      })
    }

    const shardHashes = shards.map(s => s.hash)
    const tree = new MerkleTree(shardHashes)

    const info = {
      tableName,
      rootHash: tree.getRootHash(),
      shardCount: shards.length,
      shardHashes,
      shards,
      updatedAt: Date.now()
    }

    this.tableInfo[tableName] = info
    return info
  }

  getTableInfo(tableName) {
    return this.tableInfo[tableName]
  }

  findDiffShards(localInfo, remoteInfo) {
    if (!localInfo || !remoteInfo) {
      return []
    }

    if (localInfo.rootHash === remoteInfo.rootHash) {
      return []
    }

    const minShards = Math.min(localInfo.shardCount, remoteInfo.shardCount)
    const diffs = []

    for (let i = 0; i < minShards; i++) {
      if (localInfo.shardHashes[i] !== remoteInfo.shardHashes[i]) {
        diffs.push(i)
      }
    }

    if (localInfo.shardCount !== remoteInfo.shardCount) {
      const maxShards = Math.max(localInfo.shardCount, remoteInfo.shardCount)
      for (let i = minShards; i < maxShards; i++) {
        diffs.push(i)
      }
    }

    return diffs
  }

  verifyTable(tableName, expectedRootHash, rows) {
    const info = this.computeTableMerkle(tableName, rows)
    if (info.rootHash === expectedRootHash) {
      return { match: true, diffs: [] }
    }

    const expectedShardHashes = this.tableInfo[tableName]?.shardHashes || []
    const diffs = []
    for (let i = 0; i < info.shards.length; i++) {
      if (i < expectedShardHashes.length && info.shards[i].hash !== expectedShardHashes[i]) {
        diffs.push(i)
      }
    }

    return { match: false, diffs }
  }

  getAllTableInfo() {
    return { ...this.tableInfo }
  }

  clear() {
    this.tableInfo = {}
  }
}
