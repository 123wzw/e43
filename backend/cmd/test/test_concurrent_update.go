package main

import (
	"fmt"
	"os"
	"time"

	"github.com/distributed-sql/db/internal/crdt"
	"github.com/distributed-sql/db/internal/database"
)

func main() {
	fmt.Println("=== 多节点并发更新测试 (验证修复) ===")
	fmt.Println()

	os.Remove("./test_concurrent_node1.db")
	os.Remove("./test_concurrent_node2.db")

	db1, err := database.NewDatabase("./test_concurrent_node1.db", "node-1")
	if err != nil {
		fmt.Printf("创建数据库1失败: %v\n", err)
		return
	}
	defer db1.Close()

	db2, err := database.NewDatabase("./test_concurrent_node2.db", "node-2")
	if err != nil {
		fmt.Printf("创建数据库2失败: %v\n", err)
		return
	}
	defer db2.Close()

	fmt.Println("1. 创建测试表 products (id, name, price, stock, description)")
	columns := map[string]string{
		"id":          "INTEGER PRIMARY KEY",
		"name":        "TEXT",
		"price":       "REAL",
		"stock":       "INTEGER",
		"description": "TEXT",
	}
	err = db1.CreateTable("products", columns)
	if err != nil {
		fmt.Printf("创建表失败: %v\n", err)
		return
	}
	err = db2.CreateTable("products", columns)
	if err != nil {
		fmt.Printf("创建表失败: %v\n", err)
		return
	}
	fmt.Println("   ✓ 表创建成功")
	fmt.Println()

	fmt.Println("2. 验证主键字段存储")
	pk1, err := db1.GetTablePK("products")
	if err != nil {
		fmt.Printf("获取主键失败: %v\n", err)
		return
	}
	fmt.Printf("   节点1主键字段: %s\n", pk1)
	if pk1 != "id" {
		fmt.Println("   ✗ 主键字段错误，应为 'id'")
	} else {
		fmt.Println("   ✓ 主键字段正确")
	}
	fmt.Println()

	fmt.Println("3. 节点1插入初始数据")
	err = db1.Insert("products", map[string]interface{}{
		"id":          1,
		"name":        "iPhone 15",
		"price":       5999.00,
		"stock":       100,
		"description": "Apple 智能手机",
	}, "id")
	if err != nil {
		fmt.Printf("插入失败: %v\n", err)
		return
	}
	fmt.Println("   ✓ 插入: {id:1, name:'iPhone 15', price:5999, stock:100, description:'Apple 智能手机'}")
	fmt.Println()

	fmt.Println("4. 获取节点1的变更日志并同步到节点2")
	logs1, _ := db1.GetChangeLogs(0)
	fmt.Printf("   节点1变更数: %d\n", len(logs1))
	for _, log := range logs1 {
		err = db2.ApplyChangeLog(log)
		if err != nil {
			fmt.Printf("应用变更失败: %v\n", err)
			return
		}
	}

	result2, _ := db2.Query("SELECT * FROM products WHERE id = 1")
	fmt.Printf("   节点2同步后数据: %v\n", result2)
	fmt.Println()

	fmt.Println("5. 模拟两个节点同时离线并更新不同字段")
	time.Sleep(10 * time.Millisecond)

	fmt.Println("   节点1更新: price = 5799 (降价促销)")
	err = db1.Update("products", map[string]interface{}{
		"price": 5799.00,
	}, "id", 1)
	if err != nil {
		fmt.Printf("   节点1更新失败: %v\n", err)
		return
	}

	time.Sleep(10 * time.Millisecond)
	fmt.Println("   节点2更新: stock = 50 (库存变化)")
	err = db2.Update("products", map[string]interface{}{
		"stock": 50,
	}, "id", 1)
	if err != nil {
		fmt.Printf("   节点2更新失败: %v\n", err)
		return
	}

	time.Sleep(10 * time.Millisecond)
	fmt.Println("   节点1更新: description = 'Apple 智能手机 (2024款)'")
	err = db1.Update("products", map[string]interface{}{
		"description": "Apple 智能手机 (2024款)",
	}, "id", 1)
	if err != nil {
		fmt.Printf("   节点1更新失败: %v\n", err)
		return
	}

	time.Sleep(10 * time.Millisecond)
	fmt.Println("   节点2更新: name = 'iPhone 15 (全新)'")
	err = db2.Update("products", map[string]interface{}{
		"name": "iPhone 15 (全新)",
	}, "id", 1)
	if err != nil {
		fmt.Printf("   节点2更新失败: %v\n", err)
		return
	}
	fmt.Println()

	fmt.Println("6. 查看各节点更新后的数据")
	result1, _ := db1.Query("SELECT * FROM products WHERE id = 1")
	result2, _ = db2.Query("SELECT * FROM products WHERE id = 1")
	fmt.Printf("   节点1数据: %v\n", result1)
	fmt.Printf("   节点2数据: %v\n", result2)
	fmt.Println()

	fmt.Println("7. 双向同步变更")
	logs1, _ = db1.GetChangeLogs(0)
	logs2, _ := db2.GetChangeLogs(0)
	fmt.Printf("   节点1变更数: %d, 节点2变更数: %d\n", len(logs1), len(logs2))

	fmt.Println("   应用节点2的变更到节点1...")
	for _, log := range logs2 {
		if log.NodeID == "node-1" {
			continue
		}
		err = db1.ApplyChangeLog(log)
		if err != nil {
			fmt.Printf("   应用变更失败 (node2->node1): %v\n", err)
			return
		}
		fmt.Printf("     ✓ 应用: %s %s\n", log.Operation, log.Values)
	}

	fmt.Println("   应用节点1的变更到节点2...")
	for _, log := range logs1 {
		if log.NodeID == "node-2" {
			continue
		}
		err = db2.ApplyChangeLog(log)
		if err != nil {
			fmt.Printf("   应用变更失败 (node1->node2): %v\n", err)
			return
		}
		fmt.Printf("     ✓ 应用: %s %s\n", log.Operation, log.Values)
	}
	fmt.Println()

	fmt.Println("8. 验证同步结果")
	result1, _ = db1.Query("SELECT * FROM products WHERE id = 1")
	result2, _ = db2.Query("SELECT * FROM products WHERE id = 1")
	fmt.Printf("   节点1数据: %v\n", result1)
	fmt.Printf("   节点2数据: %v\n", result2)

	if len(result1) > 0 && len(result2) > 0 {
		r1 := result1[0]
		r2 := result2[0]

		matched := true
		for k, v1 := range r1 {
			if v2, ok := r2[k]; !ok || fmt.Sprintf("%v", v1) != fmt.Sprintf("%v", v2) {
				matched = false
				fmt.Printf("   ✗ 字段 %s 不一致: node1=%v, node2=%v\n", k, v1, v2)
				break
			}
		}

		if matched {
			fmt.Println("   ✓ 两节点数据完全一致")
		} else {
			fmt.Println("   ✗ 数据不一致")
		}

		expectedPrice := 5799.0
		expectedStock := 50
		expectedName := "iPhone 15 (全新)"
		expectedDesc := "Apple 智能手机 (2024款)"

		allCorrect := true
		if r1["price"] != expectedPrice && fmt.Sprintf("%v", r1["price"]) != fmt.Sprintf("%v", expectedPrice) {
			fmt.Printf("   ✗ price 错误: %v, 期望 %v\n", r1["price"], expectedPrice)
			allCorrect = false
		}
		if fmt.Sprintf("%v", r1["stock"]) != fmt.Sprintf("%v", expectedStock) {
			fmt.Printf("   ✗ stock 错误: %v, 期望 %v\n", r1["stock"], expectedStock)
			allCorrect = false
		}
		if r1["name"] != expectedName {
			fmt.Printf("   ✗ name 错误: %v, 期望 %v\n", r1["name"], expectedName)
			allCorrect = false
		}
		if r1["description"] != expectedDesc {
			fmt.Printf("   ✗ description 错误: %v, 期望 %v\n", r1["description"], expectedDesc)
			allCorrect = false
		}

		if allCorrect {
			fmt.Println("   ✓ 所有字段值正确！并发更新未丢失")
			fmt.Println()
			fmt.Println("   修复验证成功:")
			fmt.Println("   - name: 使用了节点2的更新 (时间戳较新)")
			fmt.Println("   - price: 使用了节点1的更新")
			fmt.Println("   - stock: 使用了节点2的更新")
			fmt.Println("   - description: 使用了节点1的更新 (时间戳较新)")
		} else {
			fmt.Println("   ✗ 部分字段值不正确")
		}
	}
	fmt.Println()

	fmt.Println("9. 查看 CRDT 版本历史")
	rowID := crdt.GenerateRowID("products", 1)
	crdtRow, _ := db1.GetCRDTRow(rowID)
	fmt.Printf("   版本数: %d\n", len(crdtRow.Versions))
	for i, v := range crdtRow.Versions {
		fmt.Printf("   版本 %d: node=%s, time=%d, values=%v\n", i+1, v.NodeID, v.Timestamp, v.Values)
	}

	conflicts := crdtRow.GetConflicts()
	fmt.Printf("   冲突字段: %v\n", conflicts)

	resolved, _ := crdtRow.Resolve()
	fmt.Printf("   最终解析结果: %v\n", resolved)
	fmt.Println()

	fmt.Println("=== 测试完成 ===")

	os.Remove("./test_concurrent_node1.db")
	os.Remove("./test_concurrent_node2.db")
}
