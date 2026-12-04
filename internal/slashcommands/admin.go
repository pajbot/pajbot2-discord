package slashcommands

import (
	"fmt"
	"strings"

	"github.com/bwmarrin/discordgo"
	"github.com/pajbot/pajbot2-discord/pkg/utils"
)

func init() {
	var perms int64 = discordgo.PermissionAdministrator
	cmd := &SlashCommand{
		name: "admin",
		command: &discordgo.ApplicationCommand{
			Description: "admin utility commands",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Name:        "clear-write-perms",
					Description: "b",
					Type:        discordgo.ApplicationCommandOptionSubCommand,
				},
				{
					Name:        "resolve-users",
					Description: "attempt to resolve usernames based on a list of users",
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Options: []*discordgo.ApplicationCommandOption{
						{
							Name:        "usernames",
							Description: "Newline-separated Discord usernames",
							Type:        discordgo.ApplicationCommandOptionString,
							Required:    true,
						},
					},
				},
			},
			DefaultMemberPermissions: &perms,
		},
		handler: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			switch i.Type {
			case discordgo.InteractionApplicationCommand:
				options := i.ApplicationCommandData().Options
				if len(options) == 0 {
					s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
						Type: discordgo.InteractionResponseChannelMessageWithSource,
						Data: &discordgo.InteractionResponseData{
							Content: "No subcommand specified",
						},
					})
					return
				}

				switch options[0].Name {
				case "clear-write-perms":
					handleClearWritePerms(s, i)

				case "resolve-users":
					handleResolveUsers(s, i, options[0].Options)

				default:
					s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
						Type: discordgo.InteractionResponseChannelMessageWithSource,
						Data: &discordgo.InteractionResponseData{
							Content: fmt.Sprintf("Unknown subcommand: %s", options[0].Name),
						},
					})
				}
			}
		},
		registeredCommands: []*discordgo.ApplicationCommand{},
	}

	register(cmd)
}

func handleClearWritePerms(s *discordgo.Session, i *discordgo.InteractionCreate) {
	const dryRun = false

	channel, err := s.Channel(i.ChannelID)
	if err != nil {
		s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseChannelMessageWithSource,
			Data: &discordgo.InteractionResponseData{
				Content: fmt.Sprintf("Error getting channel: %v", err),
			},
		})
		return
	}

	updated := 0

	for _, overwrite := range channel.PermissionOverwrites {
		if overwrite.Type != discordgo.PermissionOverwriteTypeMember {
			continue
		}

		if (overwrite.Allow & discordgo.PermissionSendMessages) != 0 {
			// remove send message permission
			newAllow := overwrite.Allow & ^discordgo.PermissionSendMessages

			if dryRun {
				fmt.Println("Would have removed send message perms from", overwrite.ID)
			} else {
				fmt.Println("Removing channel send message perms from", overwrite.ID)
				err := s.ChannelPermissionSet(channel.ID, overwrite.ID, overwrite.Type, newAllow, overwrite.Deny)
				if err != nil {
					fmt.Printf("Error updating permission for %s: %v\n", overwrite.ID, err)
					continue
				}
			}

			updated++
		}
	}

	message := fmt.Sprintf("Cleared write permissions for %d user(s)", updated)
	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: message,
		},
	})
}

func handleResolveUsers(s *discordgo.Session, i *discordgo.InteractionCreate, options []*discordgo.ApplicationCommandInteractionDataOption) {
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: "Loading",
		},
	}); err != nil {
		fmt.Printf("[admin.resolve-users] error acknowledging interaction: %v", err)
		return
	}

	if len(options) == 0 {
		respondAdminError(s, i, "No usernames specified")
		return
	}

	usernames := strings.Fields(options[0].StringValue())
	if len(usernames) == 0 {
		respondAdminError(s, i, "No usernames specified")
		return
	}

	fmt.Printf("[admin.resolve-users] guild=%s resolving %d usernames", i.GuildID, len(usernames))
	members, err := getAllGuildMembers(s, i)
	if err != nil {
		respondAdminError(s, i, fmt.Sprintf("Error getting guild members: %v", err))
		return
	}
	fmt.Printf("[admin.resolve-users] guild=%s fetched %d guild members", i.GuildID, len(members))

	usernameMembers := make(map[string]*discordgo.Member)
	displayNameMembers := make(map[string]*discordgo.Member)
	for _, member := range members {
		if member == nil || member.User == nil {
			continue
		}
		usernameMembers[strings.ToLower(member.User.Username)] = member
		if member.Nick != "" {
			displayNameMembers[strings.ToLower(member.Nick)] = member
		}
		if member.User.GlobalName != "" {
			displayNameMembers[strings.ToLower(member.User.GlobalName)] = member
		}
	}

	lines := make([]string, 0, len(usernames))
	resolvedCount := 0
	for _, username := range usernames {
		resolved := usernameMembers[strings.ToLower(username)]
		matchedByDisplayName := false
		if resolved == nil {
			resolved = displayNameMembers[strings.ToLower(username)]
			matchedByDisplayName = resolved != nil
		}

		if resolved == nil || resolved.User == nil {
			lines = append(lines, fmt.Sprintf("%s: not found", username))
			continue
		}
		resolvedCount++

		note := ""
		if matchedByDisplayName {
			note = " (matched by display name)"
		}
		lines = append(lines, fmt.Sprintf("%s `%s` <@%s>%s", username, resolved.User.ID, resolved.User.ID, note))
	}

	fmt.Printf("[admin.resolve-users] guild=%s resolved %d/%d usernames", i.GuildID, resolvedCount, len(usernames))
	respondAdminLines(s, i, lines)
}

func getAllGuildMembers(s *discordgo.Session, i *discordgo.InteractionCreate) ([]*discordgo.Member, error) {
	const pageSize = 1000

	var members []*discordgo.Member
	after := "0"
	for {
		page, err := s.GuildMembers(i.GuildID, after, pageSize)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			return members, nil
		}

		members = append(members, page...)
		msg := fmt.Sprintf("[admin.resolve-users] guild=%s fetched member page size=%d total=%d", i.GuildID, len(page), len(members))
		respondAdminResult(s, i, msg)
		fmt.Print(msg)
		if len(page) < pageSize {
			return members, nil
		}
		after = page[len(page)-1].User.ID
	}
}

func respondAdminError(s *discordgo.Session, i *discordgo.InteractionCreate, message string) {
	respondAdminResult(s, i, message)
}

func respondAdminResult(s *discordgo.Session, i *discordgo.InteractionCreate, message string) {
	if _, err := s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
		Content: &message,
	}); err != nil {
		fmt.Printf("[admin.resolve-users] error editing interaction response: %v", err)
	}
}

func respondAdminLines(s *discordgo.Session, i *discordgo.InteractionCreate, lines []string) {
	const maxMessageLength = 1500

	chunks := make([]string, 0, (len(lines)+maxMessageLength-1)/maxMessageLength)
	var current string
	for _, line := range lines {
		if current != "" && utils.MessageLength(current)+1+utils.MessageLength(line) > maxMessageLength {
			chunks = append(chunks, current)
			current = ""
		}
		if current == "" {
			current = line
		} else {
			current += "\n" + line
		}
	}
	if current != "" {
		chunks = append(chunks, current)
	}

	if len(chunks) == 0 {
		respondAdminResult(s, i, "No users resolved")
		return
	}
	chunkLengths := make([]int, len(chunks))
	for index, chunk := range chunks {
		chunkLengths[index] = utils.MessageLength(chunk)
	}
	fmt.Printf("[admin.resolve-users] guild=%s sending %d response chunk(s), lengths=%v", i.GuildID, len(chunks), chunkLengths)
	respondAdminResult(s, i, chunks[0])

	for _, chunk := range chunks[1:] {
		if _, err := s.FollowupMessageCreate(i.Interaction, true, &discordgo.WebhookParams{Content: chunk}); err != nil {
			fmt.Printf("[admin.resolve-users] error sending follow-up response: %v", err)
			return
		}
	}
}
