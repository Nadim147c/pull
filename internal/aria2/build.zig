const std = @import("std");

pub fn build(b: *std.Build) void {
    const target = b.standardTargetOptions(.{});
    const optimize = b.standardOptimizeOption(.{});

    // libaria2 exposes a C++ API built with the host C++ standard library
    // (libstdc++ on Linux), whereas Zig's C++ compilation forces libc++.
    // Compile the wrapper with the system C++ compiler so the ABI matches.
    const cxx = b.graph.environ_map.get("CXX") orelse "c++";
    const pkg_config = b.graph.environ_map.get("PKG_CONFIG") orelse "pkg-config";

    const os_tag = target.result.os.tag;
    const lib_name = switch (os_tag) {
        .macos => "liba2w.dylib",
        .windows => "a2w.dll",
        else => "liba2w.so",
    };

    const cmd = b.addSystemCommand(&.{cxx});
    cmd.addArgs(&.{
        "-std=c++11",
        "-Wall",
        "-Wextra",
    });
    switch (optimize) {
        .Debug => cmd.addArgs(&.{ "-O0", "-g" }),
        .ReleaseSafe => cmd.addArg("-O2"),
        .ReleaseFast => cmd.addArg("-O3"),
        .ReleaseSmall => cmd.addArg("-Os"),
    }
    switch (os_tag) {
        .macos => cmd.addArgs(&.{ "-fPIC", "-dynamiclib" }),
        .windows => cmd.addArg("-shared"),
        else => cmd.addArgs(&.{ "-fPIC", "-shared" }),
    }

    const cflags = b.run(&.{ pkg_config, "--cflags", "libaria2" });
    var cflag_it = std.mem.tokenizeAny(u8, cflags, " \t\r\n");
    while (cflag_it.next()) |flag| {
        cmd.addArg(flag);
    }

    cmd.addFileArg(b.path("wrapper/aria2_wrapper.cpp"));
    cmd.addFileInput(b.path("wrapper/aria2_wrapper.h"));

    const libs = b.run(&.{ pkg_config, "--libs", "libaria2" });
    var lib_it = std.mem.tokenizeAny(u8, libs, " \t\r\n");
    while (lib_it.next()) |flag| {
        cmd.addArg(flag);
    }

    cmd.addArg("-o");
    const out = cmd.addOutputFileArg(lib_name);
    b.getInstallStep().dependOn(&b.addInstallLibFile(out, lib_name).step);
}
