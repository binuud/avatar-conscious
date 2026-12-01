package mcpHandler

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os/exec"
	"strings"

	"github.com/binuud/avatar-conscious/pkg/utils"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sirupsen/logrus"
)

// bearerTransport injects the Bearer token into every HTTP request.
type bearerTransport struct {
	base  http.RoundTripper
	token string
}

func (t *bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	reqCopy := req.Clone(req.Context())
	reqCopy.Header.Set("Authorization", "Bearer "+t.token)

	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(reqCopy)
}

type McpCommandHandler struct {
	name  string
	Tools []*mcp.Tool `json:"tools"`
}

// LLM returns a json string
// which has to be parsed into a equivalent structure
// this provides the input structure
type Tool_MCP_Input map[string]any

// sample "mcp-greet-server"
// NewMcpCommandHandler
// name is human readable snake case
// cmd or url can be provided, both should not be emtpy
func NewMcpCommandHandler(name string, cmd string, url string) (*McpCommandHandler, error) {

	ctx := context.Background()

	// Create a new client, with no features.
	client := mcp.NewClient(&mcp.Implementation{Name: "mcp-client", Version: "v1.0.0"}, nil)

	var session *mcp.ClientSession
	var err error

	if cmd != "" {
		transport := &mcp.CommandTransport{Command: exec.Command(cmd)}
		// Connect to a server over stdin/stdout.
		session, err = client.Connect(ctx, transport, nil)
		if err != nil {
			return nil, err
		}
	} else if url != "" {
		lowerCaseUrl := strings.ToLower(url)
		isHTTP := strings.HasPrefix(lowerCaseUrl, "http://") || strings.HasPrefix(lowerCaseUrl, "https://")
		if isHTTP {
			transport := &mcp.StreamableClientTransport{
				Endpoint: url,
			}
			// Connect to a server over stdin/stdout.
			session, err = client.Connect(ctx, transport, nil)
			if err != nil {
				return nil, err
			}
		}
	} else {
		return nil, fmt.Errorf("error both cmd and url are emtpy")
	}

	defer session.Close()

	toolList, err := session.ListTools(ctx, nil)
	if err != nil {
		return nil, err
	}

	return &McpCommandHandler{
		name:  name,
		Tools: toolList.Tools,
	}, nil
}

// HandleMcpTool
// takes in a string inoutData converts it into map<<String>
// and executes the tool call
func HandleMcpRemoteTool(remoteUrl string, mcpFunction string, inputData string, token string) (string, error) {
	var mcpParams Tool_MCP_Input
	if err := json.Unmarshal([]byte(inputData), &mcpParams); err != nil {
		return "", err
	}

	ctx := context.Background()

	// Create a new client, with no features.
	client := mcp.NewClient(&mcp.Implementation{Name: "mcp-client", Version: "v1.0.0"}, nil)
	var session *mcp.ClientSession
	var err error
	// Connect to a server over stdin/stdout.
	url := strings.ToLower(remoteUrl)
	isHTTP := strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://")
	if isHTTP {

		logrus.Debugf("HandleMcp trying to connect mcp remote server %s->%s", remoteUrl, mcpFunction)

		var authHTTPClient *http.Client = nil
		if token != "" {
			logrus.Debugf("HandleMcp with token %s", token)
			authHTTPClient = &http.Client{
				Transport: &bearerTransport{token: token},
			}
		}
		logrus.Debugf("HandleMcp auth client %v", authHTTPClient)
		transport := &mcp.StreamableClientTransport{
			Endpoint:   url,
			HTTPClient: authHTTPClient,
		}

		// Connect to a server over stdin/stdout.
		session, err = client.Connect(ctx, transport, nil)
		if err != nil {
			return "", err
		}

		defer session.Close()
		// Call a tool on the server.
		params := &mcp.CallToolParams{
			Name:      mcpFunction,
			Arguments: mcpParams,
		}
		logrus.Debugf("HandleMcp remote trying to execute mcp command %s->%s ", remoteUrl, mcpFunction)
		// logrus.Debugf("HandleMcp remote trying with params (%v)", params.Arguments)
		res, err := session.CallTool(ctx, params)
		if err != nil {
			logrus.Errorf("error HandleMcp remote %v", err)
			return "", fmt.Errorf("CallTool failed: %v", err)
		}
		if res.IsError {

			out := ""
			for _, c := range res.Content {
				out = out + c.(*mcp.TextContent).Text
				log.Print(c.(*mcp.TextContent).Text)
			}
			logrus.Errorf("error HandleMcp remote : %v, %v, %s", res.Meta, res.GetError(), out)
			return "", fmt.Errorf("tool failed %v, %s", res.GetError(), out)
		}
		out := ""
		for _, c := range res.Content {
			out = out + c.(*mcp.TextContent).Text
			log.Print(c.(*mcp.TextContent).Text)
		}

		return out, err

	} else {
		return "", fmt.Errorf("error mcp remote url is not valid %s", remoteUrl)
	}

}

// HandleMcpTool
// takes in a string inoutData converts it into map<<String>
// and executes the tool call
func HandleMcpCommandTool(command string, mcpFunction string, inputData string, token string) (string, error) {
	var mcpParams Tool_MCP_Input
	if err := json.Unmarshal([]byte(inputData), &mcpParams); err != nil {
		return "", err
	}

	ctx := context.Background()

	// Create a new client, with no features.
	client := mcp.NewClient(&mcp.Implementation{Name: "mcp-client", Version: "v1.0.0"}, nil)
	var session *mcp.ClientSession
	var err error
	logrus.Debugf("HandleMcp trying to connect mcp command %s->%s", command, mcpFunction)
	transport := &mcp.CommandTransport{Command: exec.Command(command)}
	// Connect to a server over stdin/stdout.
	session, err = client.Connect(ctx, transport, nil)
	if err != nil {
		return "", err
	}
	defer session.Close()
	// Call a tool on the server.
	params := &mcp.CallToolParams{
		Name:      mcpFunction,
		Arguments: mcpParams,
	}
	logrus.Debugf("HandleMcp command trying to execute mcp command %s->%s ", command, mcpFunction)
	logrus.Debugf("HandleMcp command trying with params (%v)", params)
	res, err := session.CallTool(ctx, params)
	if err != nil {
		logrus.Errorf("error HandleMcp %v", err)
		return "", fmt.Errorf("CallTool failed: %v", err)
	}
	if res.IsError {
		out := ""
		for _, c := range res.Content {
			out = out + c.(*mcp.TextContent).Text
			log.Print(c.(*mcp.TextContent).Text)
		}
		logrus.Errorf("error HandleMcp command : %v, %v, %s", res.Meta, res.GetError(), out)
		return "", fmt.Errorf("tool failed %v, %s", res.GetError(), out)
	}
	out := ""
	for _, c := range res.Content {
		out = out + c.(*mcp.TextContent).Text
		log.Print(c.(*mcp.TextContent).Text)
	}

	return out, err
}

// GetMCPAuthPRM
// gets the protected resources metadata discovery
func GetMCPAuthPRM(url string) (string, error) {
	baseUrl, err := utils.GetBaseUrl(url)
	if err != nil {
		return "", fmt.Errorf("cannot get baseurl from url %s: %v", url, err)
	}
	prmUrl := baseUrl + "/.well-known/oauth-protected-resource/mcp"
	logrus.Infof("prmUrl %s", prmUrl)
	return utils.GetDataFromUrl(prmUrl)

}
