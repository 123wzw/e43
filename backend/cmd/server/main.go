package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/distributed-sql/db/internal/api"
	"github.com/distributed-sql/db/internal/database"
	"github.com/distributed-sql/db/internal/merkle"
	"github.com/distributed-sql/db/internal/sync"
	"github.com/rs/cors"
)

func main() {
	addr := flag.String("addr", ":8080", "Server address")
	dbPath := flag.String("db", "./data.db", "Database path")
	nodeID := flag.String("node", "node-1", "Node ID")
	peers := flag.String("peers", "", "Comma-separated list of peer URLs")
	flag.Parse()

	if os.Getenv("NODE_ID") != "" {
		*nodeID = os.Getenv("NODE_ID")
	}
	if os.Getenv("DB_PATH") != "" {
		*dbPath = os.Getenv("DB_PATH")
	}
	if os.Getenv("PEERS") != "" {
		*peers = os.Getenv("PEERS")
	}

	peerList := []string{}
	if *peers != "" {
		for _, p := range strings.Split(*peers, ",") {
			p = strings.TrimSpace(p)
			if p != "" {
				peerList = append(peerList, p)
			}
		}
	}

	db, err := database.NewDatabase(*dbPath, *nodeID)
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}
	defer db.Close()

	syncMgr := sync.NewSyncManager(db, *nodeID, peerList)
	syncMgr.Start()

	merkleMgr := merkle.NewMerkleManager(db)
	merkleMgr.Start()

	apiHandler := api.NewAPI(db, syncMgr, merkleMgr)

	c := cors.New(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"*"},
		AllowCredentials: true,
	})

	handler := c.Handler(apiHandler.Router())

	fs := http.FileServer(http.Dir("./frontend/dist"))
	http.Handle("/", fs)
	http.Handle("/api/", handler)

	log.Printf("Starting distributed SQL node %s on %s", *nodeID, *addr)
	log.Printf("Database: %s", *dbPath)
	log.Printf("Peers: %v", peerList)

	if err := http.ListenAndServe(*addr, nil); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
