package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/distributed-sql/db/internal/crdt"
	"github.com/distributed-sql/db/internal/database"
)

func main() {
	fmt.Println("=== CRDT 功能测试 ===")
	fmt.Println()

	os.Remove("./test_node1.db")
	os.Remove("./test_node2.db")

	db1, err := database.NewDatabase("./test_node1.db", "node-1")
	if err != nil {
		fmt.Printf("创建数据库1失败: %v\n", err)
		return
	}
	defer db1.Close()

	db2, err := database.NewDatabase("./test_node2.db", "node-2")
	if err != nil {
		fmt.Printf("创建数据库2失败: %v\n", err)
		return
	}
	defer db2.Close()

	fmt.Println("1. 创建测试表 users")
	err = db1.CreateTable("users", map[string]string{
		"id":    "INTEGER PRIMARY KEY",
		"name":  "TEXT",
		"email": "TEXT",
		"age":   "INTEGER",
	})
	if err != nil {
		fmt.Printf("创建表失败: %v\n", err)
		return
	}

	err = db2.CreateTable("users", map[string]string{
		"id":    "INTEGER PRIMARY KEY",
		"name":  "TEXT",
		"email": "TEXT",
		"age":   "INTEGER",
	})
	if err != nil {
		fmt.Printf("创建表失败: %v\n", err)
		return
	}
	fmt.Println("   ✓ 表创建成功")
	fmt.Println()

	fmt.Println("2. 节点1插入数据")
	err = db1.Insert("users", map[string]interface{}{
		"id":    1,
		"name":  "张三",
		"email": "zhangsan@example.com",
		"age":   25,
	}, "id")
	if err != nil {
		fmt.Printf("插入失败: %v\n", err)
		return
	}
	fmt.Println("   ✓ 节点1插入: {id:1, name:'张三', email:'zhangsan@example.com', age:25}")
	fmt.Println()

	fmt.Println("3. 模拟节点离线并修改数据")
	time.Sleep(10 * time.Millisecond)

	err = db1.Update("users", map[string]interface{}{
		"name": "张三丰",
		"age":  26,
	}, "id", 1)
	if err != nil {
		fmt.Printf("节点1更新失败: %v\n", err)
		return
	}
	fmt.Println("   ✓ 节点1更新: name='张三丰', age=26")

	time.Sleep(10 * time.Millisecond)
	err = db2.Insert("users", map[string]interface{}{
		"id":    1,
		"name":  "张三",
		"email": "zhangsan_new@example.com",
		"age":   25,
	}, "id")
	if err != nil {
		fmt.Printf("节点2插入失败: %v\n", err)
		return
	}
	fmt.Println("   ✓ 节点2更新: email='zhangsan_new@example.com'")
	fmt.Println()

	fmt.Println("4. 获取变更日志并同步")
	logs1, _ := db1.GetChangeLogs(0)
	logs2, _ := db2.GetChangeLogs(0)

	fmt.Printf("   节点1变更数: %d\n", len(logs1))
	fmt.Printf("   节点2变更数: %d\n", len(logs2))
	fmt.Println()

	fmt.Println("5. 合并节点2的变更到节点1")
	for _, log := range logs2 {
		if log.NodeID == "node-1" {
			continue
		}
		err = db1.ApplyChangeLog(log)
		if err != nil {
			fmt.Printf("应用变更失败: %v\n", err)
			return
		}
		fmt.Printf("   ✓ 应用变更: %s from %s\n", log.Operation, log.NodeID)
	}
	fmt.Println()

	fmt.Println("6. 合并节点1的变更到节点2")
	for _, log := range logs1 {
		if log.NodeID == "node-2" {
			continue
		}
		err = db2.ApplyChangeLog(log)
		if err != nil {
			fmt.Printf("应用变更失败: %v\n", err)
			return
		}
		fmt.Printf("   ✓ 应用变更: %s from %s\n", log.Operation, log.NodeID)
	}
	fmt.Println()

	fmt.Println("7. 验证同步结果")
	result1, _ := db1.Query("SELECT * FROM users WHERE id = 1")
	result2, _ := db2.Query("SELECT * FROM users WHERE id = 1")

	fmt.Printf("   节点1数据: %v\n", result1)
	fmt.Printf("   节点2数据: %v\n", result2)

	if len(result1) > 0 && len(result2) > 0 {
		r1 := result1[0]
		r2 := result2[0]
		
		matched := true
		for k, v1 := range r1 {
			if v2, ok := r2[k]; !ok || fmt.Sprintf("%v", v1) != fmt.Sprintf("%v", v2) {
				matched = false
				break
			}
		}

		if matched {
			fmt.Println("   ✓ 数据同步成功，两个节点数据一致")
			if r1["name"] == "张三丰" && r1["email"] == "zhangsan_new@example.com" {
				fmt.Println("   ✓ CRDT 合并正确: 保留了两个节点的修改")
				fmt.Println("     - name 使用了节点1的更新 (时间戳较新)")
				fmt.Println("     - email 使用了节点2的更新")
			}
		} else {
			fmt.Println("   ✗ 数据不一致")
		}
	}
	fmt.Println()

	fmt.Println("8. 查看 CRDT 版本历史")
	rowID := crdt.GenerateRowID("users", 1)
	crdtRow, _ := db1.GetCRDTRow(rowID)
	rowJSON, _ := json.MarshalIndent(crdtRow, "", "  ")
	fmt.Printf("   版本历史:\n%s\n", string(rowJSON))
	fmt.Println()

	conflicts := crdtRow.GetConflicts()
	fmt.Printf("   冲突字段: %v\n", conflicts)

	resolved, deleted := crdtRow.Resolve()
	fmt.Printf("   解析结果: %v, deleted=%v\n", resolved, deleted)
	fmt.Println()

	fmt.Println("=== 测试完成 ===")

	os.Remove("./test_node1.db")
	os.Remove("./test_node2.db")
}
