package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const manifestFileName = "manifest.json"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	var err error
	switch os.Args[1] {
	case "pack":
		err = runPack(os.Args[2:])
	case "inspect":
		err = runInspect(os.Args[2:])
	case "verify":
		err = runVerify(os.Args[2:])
	case "plan":
		err = runPlan(os.Args[2:])
	case "frame":
		err = runFrame(os.Args[2:])
	case "sim":
		err = runSim(os.Args[2:])
	case "validate":
		err = runValidate(os.Args[2:])
	case "wasmgen":
		err = runWasmGen(os.Args[2:])
	case "keygen":
		err = runKeygen(os.Args[2:])
	case "-h", "--help", "help":
		usage()
		return
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "ankoo: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `ankoo - pack, inspect and plan .ankoo modules

  ankoo pack      -dir <module-dir> [-out file.ankoo] [-key private.pem]
  ankoo inspect   <file.ankoo>
  ankoo verify    -pub public.pem <file.ankoo>
  ankoo plan      <file.ankoo>...
  ankoo frame     <file.ankoo>... [-locale zh] [-click id1,id2]
  ankoo sim       [-examples next/examples] [-locale zh]
  ankoo validate  -dir <module-dir> | <manifest.json>
  ankoo wasmgen   -view <json|@file> [-invoke <json|@file>] [-imports a,b] [-calls a,b] [-out code.wasm]
  ankoo keygen    -out <prefix>

A module is one file: manifest, code and assets travel together, so a shipped
client can mount it later without a rebuild.
`)
}

func runPack(args []string) error {
	flags := flag.NewFlagSet("pack", flag.ExitOnError)
	dir := flags.String("dir", "", "module directory holding manifest.json")
	out := flags.String("out", "", "output .ankoo path")
	keyPath := flags.String("key", "", "Ed25519 private key PEM (omit for an unsigned dev build)")
	flags.Parse(args)

	if *dir == "" {
		return fmt.Errorf("pack needs -dir")
	}
	manifest, payload, err := readModuleDir(*dir)
	if err != nil {
		return err
	}

	var key ed25519.PrivateKey
	if *keyPath != "" {
		key, err = LoadPrivateKey(*keyPath)
		if err != nil {
			return fmt.Errorf("read signing key: %w", err)
		}
	}

	data, err := BuildPackage(manifest, payload, key)
	if err != nil {
		return err
	}

	target := *out
	if target == "" {
		target = manifest.ID + ".ankoo"
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		return err
	}
	fmt.Printf("packed %s %s -> %s (%d bytes, %s)\n",
		manifest.ID, manifest.Version, target, len(data), signedLabel(key != nil))
	return nil
}

func runInspect(args []string) error {
	flags := flag.NewFlagSet("inspect", flag.ExitOnError)
	flags.Parse(args)
	if flags.NArg() != 1 {
		return fmt.Errorf("inspect needs exactly one .ankoo file")
	}
	pkg, err := loadPackage(flags.Arg(0))
	if err != nil {
		return err
	}
	m := pkg.Manifest
	fmt.Printf("id:          %s\n", m.ID)
	fmt.Printf("version:     %s\n", m.Version)
	fmt.Printf("abi:         %d\n", m.ABI)
	fmt.Printf("license:     %s\n", m.License)
	if m.Publisher != "" {
		fmt.Printf("publisher:   %s\n", m.Publisher)
	}
	if m.Entry != "" {
		fmt.Printf("entry:       %s\n", m.Entry)
	}
	if m.Runtime != "" {
		fmt.Printf("runtime:     %s\n", m.Runtime)
	}
	if len(m.Dynamic) > 0 {
		fmt.Printf("dynamic:     %s\n", strings.Join(m.Dynamic, ", "))
	}
	fmt.Printf("signature:   %s\n", signedLabel(pkg.Signed()))
	fmt.Printf("digest:      %s\n", hex.EncodeToString(pkg.Digest[:]))

	if len(m.Provides.Slots) > 0 {
		fmt.Printf("provides:    %s\n", strings.Join(m.Provides.Slots, ", "))
	}
	if len(m.Provides.Services) > 0 {
		fmt.Printf("services:    %s\n", strings.Join(m.Provides.Services, ", "))
	}
	if len(m.Requires) > 0 {
		var names []string
		for _, requirement := range m.Requires {
			if requirement.Slot != "" {
				names = append(names, "slot:"+requirement.Slot)
			} else {
				names = append(names, "service:"+requirement.Service)
			}
		}
		fmt.Printf("requires:    %s\n", strings.Join(names, ", "))
	}
	if len(m.Capabilities) > 0 {
		fmt.Printf("capabilities:%s\n", " "+strings.Join(m.Capabilities, ", "))
	}
	if len(m.Contributes) > 0 {
		fmt.Println("contributes:")
		for _, contribution := range m.Contributes {
			fmt.Printf("  - %s -> %s (order %d)\n", contribution.Slot, contribution.View, contribution.Order)
		}
	}

	names := make([]string, 0, len(pkg.Files))
	for name := range pkg.Files {
		names = append(names, name)
	}
	sort.Strings(names)
	fmt.Printf("files:       %d (%s)\n", len(names), strings.Join(names, ", "))
	return nil
}

func runVerify(args []string) error {
	flags := flag.NewFlagSet("verify", flag.ExitOnError)
	pubPath := flags.String("pub", "", "Ed25519 public key PEM")
	flags.Parse(args)
	if *pubPath == "" || flags.NArg() != 1 {
		return fmt.Errorf("verify needs -pub <public.pem> <file.ankoo>")
	}
	pkg, err := loadPackage(flags.Arg(0))
	if err != nil {
		return err
	}
	publicKey, err := LoadPublicKey(*pubPath)
	if err != nil {
		return fmt.Errorf("read public key: %w", err)
	}
	if err := pkg.VerifySignature(publicKey); err != nil {
		return err
	}
	fmt.Printf("ok: %s %s is signed by the supplied key\n", pkg.Manifest.ID, pkg.Manifest.Version)
	return nil
}

func runPlan(args []string) error {
	flags := flag.NewFlagSet("plan", flag.ExitOnError)
	flags.Parse(args)
	if flags.NArg() == 0 {
		return fmt.Errorf("plan needs at least one .ankoo file")
	}

	var modules []Module
	for _, path := range flags.Args() {
		pkg, err := loadPackage(path)
		if err != nil {
			return err
		}
		modules = append(modules, Module{
			Manifest: pkg.Manifest,
			Source:   path,
			Signed:   pkg.Signed(),
			Official: strings.HasPrefix(pkg.Manifest.ID, "official."),
		})
	}

	resolution, err := Resolve(modules)
	fmt.Print(resolution.Render())
	return err
}

// runFrame mounts modules, renders the first frame, then replays a click
// sequence. It is the headless stand-in for the shipped client: whatever this
// prints is what the host must draw.
func runFrame(args []string) error {
	flagArgs, files := splitFlags(args)
	flags := flag.NewFlagSet("frame", flag.ExitOnError)
	locale := flags.String("locale", "zh", "interface language")
	clicks := flags.String("click", "", "comma separated node ids to activate in order")
	flags.Parse(flagArgs)
	if len(files) == 0 {
		return fmt.Errorf("frame needs at least one .ankoo file")
	}

	var modules []Module
	for _, path := range files {
		pkg, err := loadPackage(path)
		if err != nil {
			return err
		}
		modules = append(modules, Module{
			Manifest: pkg.Manifest,
			Source:   path,
			Signed:   pkg.Signed(),
			Code:     pkg.Files[pkg.Manifest.Entry],
		})
	}

	kernel, err := NewKernel(modules, *locale)
	if err != nil {
		return err
	}
	host := NewLocalHost()
	for id, failure := range kernel.LoadRuntimes(host) {
		fmt.Printf("! %s: %v\n", id, failure)
	}

	fmt.Print(RenderFrame(kernel.Frame(), *locale))
	for _, id := range strings.Split(*clicks, ",") {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		message, err := kernel.Click(id)
		if err != nil {
			return fmt.Errorf("click %s: %w", id, err)
		}
		fmt.Printf("\n> click %s: %s\n\n", id, message)
		fmt.Print(RenderFrame(kernel.Frame(), *locale))
	}
	fmt.Println()
	fmt.Print(kernel.Status())
	return nil
}

// runSim plays a full user journey through the platform: install, tap, approve,
// disable, uninstall. It is the closest thing to running the real client
// without a renderer.
func runSim(args []string) error {
	flagArgs, positional := splitFlags(args)
	flags := flag.NewFlagSet("sim", flag.ExitOnError)
	examples := flags.String("examples", "next/examples", "directory holding the example modules")
	locale := flags.String("locale", "zh", "interface language")
	flags.Parse(flagArgs)
	_ = positional

	packages := map[string]*Package{}
	for _, id := range []string{
		"official.shell.base",
		"official.app.music",
		"official.app.notes",
		"official.ide",
		"official.agent.team",
		"dev.capability.probe",
	} {
		pkg, err := packageFromDir(filepath.Join(*examples, id))
		if err != nil {
			return err
		}
		packages[id] = pkg
	}

	app := NewApp(*locale)
	app.AllowUnsigned(true)

	step := func(note string) { fmt.Printf("\n── %s\n", note) }
	showFrame := func() { fmt.Print(RenderFrame(app.Frame(), *locale)) }

	step("首次启动：没有任何模组")
	showFrame()

	step("安装内置外壳（bundled）")
	if err := app.Install(packages["official.shell.base"], TrustBundled); err != nil {
		return err
	}
	showFrame()

	step("从市场安装音乐（community）")
	if err := app.Install(packages["official.app.music"], TrustCommunity); err != nil {
		return err
	}
	fmt.Println("菜单仍是收起的，音乐只是挂在 shell.menu.items 上")

	step("点左上角三横线")
	if _, err := app.Click("base.hamburger"); err != nil {
		return err
	}
	showFrame()

	step("点菜单里的音乐")
	if _, err := app.Click("music.menuEntry"); err != nil {
		return err
	}
	showFrame()

	step("返回大厅")
	if _, err := app.Click("music.back"); err != nil {
		return err
	}

	step("从市场安装便签：第一个用 code.wasm 绘制界面的模组")
	if err := app.Install(packages["official.app.notes"], TrustCommunity); err != nil {
		return err
	}
	fmt.Println("清单里的 notes.main 只是降级视图，真正的界面由 wasm 返回")

	step("点菜单里的便签")
	if _, err := app.Click("notes.menuEntry"); err != nil {
		return err
	}
	showFrame()

	step("点“新建便签”：动作送进 code.wasm，模组返回新界面")
	if _, err := app.Click("notes.add"); err != nil {
		return err
	}
	showFrame()

	step("返回大厅")
	if _, err := app.Click("notes.back"); err != nil {
		return err
	}

	step("装一个越权探针：代码调用没声明的 audit.append 与 net.fetch")
	if err := app.Install(packages["dev.capability.probe"], TrustCommunity); err != nil {
		return err
	}
	showFrame()
	fmt.Println("探针的视图照常显示，但两次调用都被拒绝，并留下审计记录")

	step("先装 Agent Team（缺 IDE 服务）")
	if err := app.Install(packages["official.agent.team"], TrustCommunity); err != nil {
		return err
	}
	fmt.Print(app.Report())

	step("再装 IDE：Agent Team 的需求被满足，自动挂载")
	if err := app.Install(packages["official.ide"], TrustBundled); err != nil {
		return err
	}
	showFrame()

	step("Agent 想跑测试：只能申请审批")
	if _, err := app.Click("team.run"); err != nil {
		return err
	}
	fmt.Print(app.Report())
	if err := app.Decide("ap-1", true); err != nil {
		return err
	}
	fmt.Println("审批通过：ap-1 approved")

	step("停用外壳：降级外壳接管，音乐条目转入 pending")
	if err := app.Disable("official.shell.base"); err != nil {
		return err
	}
	showFrame()
	fmt.Print(app.Report())

	step("重新启用外壳：界面原样回来")
	if err := app.Enable("official.shell.base"); err != nil {
		return err
	}
	fmt.Print(app.Report())

	step("卸载音乐")
	if err := app.Uninstall("official.app.music"); err != nil {
		return err
	}
	if _, err := app.Click("base.hamburger"); err != nil {
		return err
	}
	showFrame()

	step("审计日志（只追加，不可编辑）")
	fmt.Print(app.AuditReport())
	return nil
}

// packageFromDir builds a real .ankoo in memory and parses it back, so the
// simulation exercises the same container code the client uses.
func packageFromDir(dir string) (*Package, error) {
	manifest, payload, err := readModuleDir(dir)
	if err != nil {
		return nil, err
	}
	data, err := BuildPackage(manifest, payload, nil)
	if err != nil {
		return nil, err
	}
	return ParsePackage(data)
}

// runWasmGen writes a real ABI module from a view tree, so a module author can
// try the host contract before installing a language SDK.
func runWasmGen(args []string) error {
	flags := flag.NewFlagSet("wasmgen", flag.ExitOnError)
	view := flags.String("view", "", "view JSON, or @file holding it")
	invoke := flags.String("invoke", "", "view JSON returned after an action, or @file")
	imports := flags.String("imports", "", "comma separated host imports, for example ankoo_fs_read")
	calls := flags.String("calls", "", "imports the module calls while rendering")
	out := flags.String("out", "code.wasm", "output path")
	flags.Parse(args)

	if strings.TrimSpace(*view) == "" {
		return fmt.Errorf("wasmgen needs -view <json|@file>")
	}
	viewJSON, err := readTextArgument(*view)
	if err != nil {
		return err
	}
	invokeJSON, err := readTextArgument(*invoke)
	if err != nil {
		return err
	}

	code, err := EmitABIModule(wasmSpec{
		View:    viewJSON,
		Invoke:  invokeJSON,
		Imports: splitList(*imports),
		Calls:   splitList(*calls),
	})
	if err != nil {
		return err
	}
	if err := os.WriteFile(*out, code, 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s (%d bytes, host ABI %d)\n", *out, len(code), hostABIVersion)
	return nil
}

// readTextArgument accepts either a literal value or @file.
func readTextArgument(value string) (string, error) {
	if !strings.HasPrefix(value, "@") {
		return value, nil
	}
	data, err := os.ReadFile(strings.TrimPrefix(value, "@"))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func splitList(value string) []string {
	var out []string
	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}

func runValidate(args []string) error {
	flags := flag.NewFlagSet("validate", flag.ExitOnError)
	dir := flags.String("dir", "", "module directory holding manifest.json")
	flags.Parse(args)

	path := *dir
	if path == "" {
		if flags.NArg() != 1 {
			return fmt.Errorf("validate needs -dir <module-dir> or a manifest.json path")
		}
		path = flags.Arg(0)
	}
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		path = filepath.Join(path, manifestFileName)
	}
	manifest, err := readManifest(path)
	if err != nil {
		return err
	}
	if issues := manifest.Validate(); len(issues) > 0 {
		return fmt.Errorf("%s is invalid:\n  %s", path, strings.Join(issues, "\n  "))
	}
	fmt.Printf("ok: %s %s is valid\n", manifest.ID, manifest.Version)
	return nil
}

func runKeygen(args []string) error {
	flags := flag.NewFlagSet("keygen", flag.ExitOnError)
	out := flags.String("out", "publisher", "output prefix for <prefix>.key and <prefix>.pub")
	flags.Parse(args)

	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	encodedPrivate, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		return err
	}
	encodedPublic, err := x509.MarshalPKIXPublicKey(publicKey)
	if err != nil {
		return err
	}
	privatePEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encodedPrivate})
	publicPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: encodedPublic})
	if err := os.WriteFile(*out+".key", privatePEM, 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(*out+".pub", publicPEM, 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s.key and %s.pub\n", *out, *out)
	return nil
}

func loadPackage(path string) (*Package, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	pkg, err := ParsePackage(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return pkg, nil
}

func readManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	return &manifest, nil
}

// readModuleDir turns a module directory into a manifest plus payload files.
// manifest.json itself never enters the payload: it is the manifest section.
func readModuleDir(dir string) (*Manifest, map[string][]byte, error) {
	manifestPath := filepath.Join(dir, manifestFileName)
	manifest, err := readManifest(manifestPath)
	if err != nil {
		return nil, nil, err
	}

	payload := map[string][]byte{}
	err = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if relative == manifestFileName {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		payload[relative] = content
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return manifest, payload, nil
}

// splitFlags separates -flag value pairs from positional arguments, so that
// `ankoo frame a.ankoo -locale zh` works as naturally as the other order.
func splitFlags(args []string) (flagArgs, positional []string) {
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positional = append(positional, arg)
			continue
		}
		flagArgs = append(flagArgs, arg)
		if strings.Contains(arg, "=") || arg == "-h" || arg == "--help" {
			continue
		}
		if index+1 < len(args) {
			index++
			flagArgs = append(flagArgs, args[index])
		}
	}
	return flagArgs, positional
}

func signedLabel(signed bool) string {
	if signed {
		return "signed"
	}
	return "unsigned (development only)"
}
