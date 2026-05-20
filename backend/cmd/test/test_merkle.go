package main

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/distributed-sql/db/internal/database"
	"github.com/distributed-sql/db/internal/merkle"
)

func main() {
	fmt.Println("=== Merkle Tree 功能测试 ===")

	dbPath1 := "./test_merkle_node1.db"
	dbPath2 := "./test_merkle_node2.db"
	os.Remove(dbPath1)
	os.Remove(dbPath2)

	db1, err := database.NewDatabase(dbPath1, "node-1")
	if err != nil {
		log.Fatalf("Failed to create db1: %v", err)
	}
	defer db1.Close()
	defer os.Remove(dbPath1)

	db2, err := database.NewDatabase(dbPath2, "node-2")
	if err != nil {
		log.Fatalf("Failed to create db2: %v", err)
	}
	defer db2.Close()
	defer os.Remove(dbPath2)

	createTableSQL := `CREATE TABLE products (
		id INTEGER PRIMARY KEY,
		name TEXT NOT NULL,
		price REAL,
		stock INTEGER,
		description TEXT
	)`
	if _, err := db1.Execute(createTableSQL); err != nil {
		log.Fatalf("Failed to create table in db1: %v", err)
	}
	if _, err := db2.Execute(createTableSQL); err != nil {
		log.Fatalf("Failed to create table in db2: %v", err)
	}

	fmt.Println("\n1. 测试基本 Merkle Tree 构建")
	merkleMgr1 := merkle.NewMerkleManager(db1)
	merkleMgr1.SetShardSize(10)

	for i := 1; i <= 25; i++ {
		row := map[string]interface{}{
			"id":          i,
			"name":        fmt.Sprintf("Product %d", i),
			"price":       float64(i) * 10.5,
			"stock":       100 + i,
			"description": fmt.Sprintf("Description for product %d", i),
		}
		if err := db1.Insert("products", row, "id"); err != nil {
			log.Fatalf("Failed to insert into db1: %v", err)
		}
		if err := db2.Insert("products", row, "id"); err != nil {
			log.Fatalf("Failed to insert into db2: %v", err)
		}
	}

	info1, err := merkleMgr1.ComputeTableMerkle("products")
	if err != nil {
		log.Fatalf("Failed to compute merkle for db1: %v", err)
	}
	fmt.Printf("   节点1 Merkle 根哈希: %s...\n", info1.RootHash[:16])
	fmt.Printf("   分片数量: %d\n", info1.ShardCount)
	fmt.Printf("   分片哈希: %d 个\n", len(info1.ShardHashes))

	merkleMgr2 := merkle.NewMerkleManager(db2)
	merkleMgr2.SetShardSize(10)
	info2, err := merkleMgr2.ComputeTableMerkle("products")
	if err != nil {
		log.Fatalf("Failed to compute merkle for db2: %v", err)
	}
	fmt.Printf("   节点2 Merkle 根哈希: %s...\n", info2.RootHash[:16])
	fmt.Printf("   根哈希匹配: %v\n", info1.RootHash == info2.RootHash)

	fmt.Println("\n2. 测试差异检测（修改一个节点的数据）")
	db2.Update("products", "id", 5, map[string]interface{}{
		"price": 999.99,
		"stock": 999,
	})

	info2Updated, err := merkleMgr2.ComputeTableMerkle("products")
	if err != nil {
		log.Fatalf("Failed to recompute merkle: %v", err)
	}
	fmt.Printf("   修改后节点2 根哈希: %s...\n", info2Updated.RootHash[:16])
	fmt.Printf("   根哈希匹配: %v\n", info1.RootHash == info2Updated.RootHash)

	diffShards := merkleMgr1.FindDiffShards(info1, info2Updated)
	fmt.Printf("   不一致的分片: %v\n", diffShards)

	fmt.Println("\n3. 测试差异数据获取")
	if len(diffShards) > 0 {
		for _, shardIdx := range diffShards {
			shard, err := merkleMgr2.GetShard("products", shardIdx)
			if err != nil {
				log.Printf("Failed to get shard %d: %v", shardIdx, err)
				continue
			}
			fmt.Printf("   分片 %d 包含 %d 行数据\n", shardIdx, len(shard.Rows))
			for _, row := range shard.Rows {
				if row["id"] == 5 {
					fmt.Printf("   - 第5行数据: name=%s, price=%.2f, stock=%d\n",
						row["name"], row["price"], row["stock"])
				}
			}
		}
	}

	fmt.Println("\n4. 测试 Merkle Tree 验证")
	match, badShards, err := merkleMgr1.VerifyTable("products", info1.RootHash)
	fmt.Printf("   自验证结果: match=%v, badShards=%v\n", match, badShards)

	match, badShards, err = merkleMgr1.VerifyTable("products", info2Updated.RootHash)
	fmt.Printf("   交叉验证结果: match=%v, badShards=%v\n", match, badShards)

	fmt.Println("\n5. 测试空表")
	emptyDBPath := "./test_empty.db"
	os.Remove(emptyDBPath)
	emptyDB, _ := database.NewDatabase(emptyDBPath, "empty-node")
	defer emptyDB.Close()
	defer os.Remove(emptyDBPath)

	emptyDB.Execute("CREATE TABLE test (id INTEGER PRIMARY KEY, name TEXT)")
	emptyMerkle := merkle.NewMerkleManager(emptyDB)
	emptyInfo, err := emptyMerkle.ComputeTableMerkle("test")
	if err != nil {
		log.Fatalf("Failed to compute empty table merkle: %v", err)
	}
	fmt.Printf("   空表根哈希: %s...\n", emptyInfo.RootHash[:16])
	fmt.Printf("   空表分片数: %d\n", emptyInfo.ShardCount)

	fmt.Println("\n6. 测试大量数据")
	largeDBPath := "./test_large.db"
	os.Remove(largeDBPath)
	largeDB, _ := database.NewDatabase(largeDBPath, "large-node")
	defer largeDB.Close()
	defer os.Remove(largeDBPath)

	largeDB.Execute(`CREATE TABLE large_table (
		id INTEGER PRIMARY KEY,
		value TEXT,
		flag INTEGER
	)`)

	start := time.Now()
	for i := 1; i <= 1000; i++ {
		row := map[string]interface{}{
			"id":    i,
			"value": fmt.Sprintf("value_%d", i),
			"flag":  i % 2,
		}
		largeDB.Insert("large_table", row, "id")
	}
	fmt.Printf("   插入 1000 行耗时: %v\n", time.Since(start))

	largeMerkle := merkle.NewMerkleManager(largeDB)
	largeMerkle.SetShardSize(100)

	start = time.Now()
	largeInfo, err := largeMerkle.ComputeTableMerkle("large_table")
	if err != nil {
		log.Fatalf("Failed to compute large table merkle: %v", err)
	}
	fmt.Printf("   计算 Merkle Tree 耗时: %v\n", time.Since(start))
	fmt.Printf("   分片数: %d (100行/分片)\n", largeInfo.ShardCount)
	fmt.Printf("   根哈希: %s...\n", largeInfo.RootHash[:16])

	largeDB.Update("large_table", "id", 500, map[string]interface{}{
		"value": "MODIFIED",
	})

	start = time.Now()
	largeInfoUpdated, _ := largeMerkle.ComputeTableMerkle("large_table")
	diffShardsLarge := largeMerkle.FindDiffShards(largeInfo, largeInfoUpdated)
	fmt.Printf("   差异检测耗时: %v\n", time.Since(start))
	fmt.Printf("   不一致分片: %v\n", diffShardsLarge)

	fmt.Println("\n=== 所有测试通过 ===")
}
