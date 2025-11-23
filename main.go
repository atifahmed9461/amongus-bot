package main

import (
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"github.com/bwmarrin/discordgo"
	_ "modernc.org/sqlite"
)

// Global variables
var (
	Token string
	DB    *sql.DB
)

func init() {
	flag.StringVar(&Token, "t", "", "Bot Token")
	flag.Parse()
}

func main() {
	if Token == "" {
		log.Println("No token provided. Please run with -t <bot token>")
		return
	}

	// Initialize Database
	var err error
	DB, err = InitDB("./amongus.db")
	if err != nil {
		log.Fatalf("Error initializing database: %v", err)
	}
	defer DB.Close()

	// Create a new Discord session using the provided bot token.
	dg, err := discordgo.New("Bot " + Token)
	if err != nil {
		log.Fatalf("Error creating Discord session: %v", err)
	}

	// Register the messageCreate func as a callback for MessageCreate events.
	dg.AddHandler(messageCreate)
	dg.AddHandler(interactionCreate)
	dg.AddHandler(channelDelete)

	// In this example, we only care about receiving message events.
	dg.Identify.Intents = discordgo.IntentsGuilds | discordgo.IntentsGuildMessages | discordgo.IntentsGuildVoiceStates

	// Open a websocket connection to Discord and begin listening.
	err = dg.Open()
	if err != nil {
		log.Fatalf("Error opening connection: %v", err)
	}

	// Better Console Output
	// ANSI Color Codes
	red := "\033[31m"
	cyan := "\033[36m"
	reset := "\033[0m"

	fmt.Println(red + `
    _                               _   _       
   / \   _ __ ___   ___  _ __ __ _ | | | | ___  
  / _ \ | '_ ' _ \ / _ \| '__/ _' || | | |/ __| 
 / ___ \| | | | | | (_) | | | (_| || |_| |\__ \ 
/_/   \_\_| |_| |_|\___/|_|  \__, | \___/ |___/ 
                             |___/              
	` + reset)
	fmt.Println(cyan + "       Created by atifahmed143" + reset)
	fmt.Println()

	log.Printf("Logged in as: %s#%s", dg.State.User.Username, dg.State.User.Discriminator)
	log.Println("Bot is now running. Press CTRL-C to exit.")
	
	sc := make(chan os.Signal, 1)
	signal.Notify(sc, syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	<-sc

	log.Println("Shutting down...")
	// Cleanly close down the Discord session.
	dg.Close()
}
