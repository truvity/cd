package registryread_test

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/truvity/k8s/pkg/aws/podidentity"

	"github.com/truvity/cd/deploy/pulumi/registryread"
)

// registration is what decides a resource's URN (type, parent, name), its
// inputs and the options the engine acts on.
type registration struct {
	Type          string
	Name          string
	Parent        string
	Inputs        map[string]any
	Aliases       int
	Protect       bool
	IgnoreChanges []string
	ImportID      string
}

type registrations struct {
	mocks
	all []registration
}

func (m *registrations) NewResource(args pulumi.MockResourceArgs) (string, resource.PropertyMap, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	rpc := args.RegisterRPC
	m.all = append(m.all, registration{
		Type:          args.TypeToken,
		Name:          args.Name,
		Parent:        rpc.GetParent(),
		Inputs:        args.Inputs.Mappable(),
		Aliases:       len(rpc.GetAliases()),
		Protect:       rpc.GetProtect(),
		IgnoreChanges: rpc.GetIgnoreChanges(),
		ImportID:      rpc.GetImportId(),
	})

	return args.Name + "_id", args.Inputs, nil
}

// render registers one identity with the default names and returns every
// registration as JSON, sorted by type and name.
func render(t *testing.T, args registryread.Args) string {
	t.Helper()

	m := &registrations{}

	err := pulumi.RunErr(func(ctx *pulumi.Context) error {
		provider, err := aws.NewProvider(ctx, "east", &aws.ProviderArgs{Region: pulumi.String("region-1")})
		if err != nil {
			return err
		}

		args.Provider = provider
		_, err = registryread.New(ctx, "east-argocd", args)

		return err
	}, pulumi.WithMocks("project", "stack", m))
	if err != nil {
		t.Fatal(err)
	}

	got := slices.DeleteFunc(m.all, func(r registration) bool { return strings.HasPrefix(r.Type, "pulumi:providers:") })
	slices.SortFunc(got, func(a, b registration) int { return strings.Compare(a.Type+a.Name, b.Type+b.Name) })

	raw, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatal(err)
	}

	return string(raw) + "\n"
}

// neutral replaces the default partition of every ARN: a golden is a tracked
// file of a public repository, which holds no literal ARN.
func neutral(got string) string {
	return strings.ReplaceAll(got, "arn:"+"aws"+":", "arn:PARTITION:")
}

func golden(t *testing.T, file, got string) {
	t.Helper()

	want, err := os.ReadFile("testdata/" + file)
	if err != nil {
		t.Fatalf("%v; registered:\n%s", err, got)
	}

	if got != string(want) {
		t.Errorf("%s: the registrations changed:\n%s", file, got)
	}
}

// Outside EKS the role trusts the cluster's OIDC provider and no association
// is registered.
func TestNewWebIdentity(t *testing.T) {
	t.Parallel()

	got := render(t, registryread.Args{
		Mode: podidentity.ModeIRSA, Issuer: "https://issuer.example.com/cluster", AccountID: "4343", Partition: "aws-cn",
		RoleName: "east-argocd-registry", Description: "Argo CD reads the chart registry",
		Reader: registryread.ArgoCDRepoCreds, RegistryAccountID: "4242", RegistryRegion: "region-2",
	})

	for _, want := range []string{
		"sts:AssumeRoleWithWebIdentity",
		":iam::4343:oidc-provider/issuer.example.com/cluster",
		"arn:" + "aws-cn" + ":",
		"system:serviceaccount:argocd:argocd-ecr-updater",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("registrations lack %q:\n%s", want, got)
		}
	}

	if strings.Contains(got, "PodIdentityAssociation") || strings.Contains(got, "pods.eks.amazonaws.com") {
		t.Errorf("web identity registered Pod Identity parts:\n%s", got)
	}
}

func TestNewRefusesFieldsOfTheOtherMode(t *testing.T) {
	t.Parallel()

	irsa := registryread.Args{Mode: podidentity.ModeIRSA, Issuer: "https://issuer.example.com", AccountID: "4343"}

	for name, tc := range map[string]struct {
		args registryread.Args
		set  func(*registryread.Args)
		want string
	}{
		"issuer without the mode":   {registryread.Args{ClusterName: "east", AccountID: "4343"}, func(a *registryread.Args) { a.Issuer = "https://issuer.example.com" }, "Issuer is set"},
		"provider without the mode": {registryread.Args{ClusterName: "east", AccountID: "4343"}, func(a *registryread.Args) { a.ProviderARN = "p" }, "ProviderARN is set"},
		"cluster name":              {irsa, func(a *registryread.Args) { a.ClusterName = "east" }, "ClusterName is set"},
		"region":                    {irsa, func(a *registryread.Args) { a.Region = "region-1" }, "Region is set"},
		"no issuer":                 {irsa, func(a *registryread.Args) { a.Issuer = "" }, "Issuer is empty"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			args := tc.args
			args.RoleName, args.Description, args.Reader = "r", "d", registryread.ArgoCDRepoCreds
			args.RegistryAccountID, args.RegistryRegion = "4242", "region-2"
			tc.set(&args)

			err := pulumi.RunErr(func(ctx *pulumi.Context) error {
				provider, err := aws.NewProvider(ctx, "east", &aws.ProviderArgs{Region: pulumi.String("region-1")})
				if err != nil {
					return err
				}

				args.Provider = provider
				_, err = registryread.New(ctx, "x", args)

				return err
			}, pulumi.WithMocks("project", "stack", &mocks{}))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

// The registrations of the default mode are those of the live identities: any
// difference here is a change to a consumer's stack.
func TestPodIdentityRegistrationsGolden(t *testing.T) {
	t.Parallel()

	golden(t, "pod-identity.json", neutral(render(t, registryread.Args{
		ClusterName: "east", Region: "region-1", AccountID: "4343", PermissionsBoundary: "boundary",
		RoleName: "east-argocd-registry", Description: "Argo CD reads the chart registry",
		Reader: registryread.ArgoCDRepoCreds, RegistryAccountID: "4242", RegistryRegion: "region-2",
	})))
}
