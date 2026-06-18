fn main() -> Result<(), Box<dyn std::error::Error>> {
    // protox compiles .proto files without needing the system `protoc` binary
    let file_descriptor_set = protox::compile(
        &[
            "../../proto/robot.proto",
            "../../proto/skill.proto",
            "../../proto/fleet.proto",
            "../../proto/federated.proto",
        ],
        &["../../proto"],
    )?;

    tonic_build::configure()
        .build_server(false)
        .build_client(true)
        .compile_fds(file_descriptor_set)?;

    Ok(())
}
