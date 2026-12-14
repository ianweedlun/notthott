use clap::Parser;
use notthott_data::ReadModel;
use std::fs;
use std::path::Path;

#[derive(Parser)]
#[command(author, version, about, long_about = None)]
struct Args {
    /// Path to the read model JSON file
    #[arg(long = "read-model")]
    read_model_path: String,

    /// Output directory for generated pages
    #[arg(long = "out")]
    output_dir: String,
}

fn main() -> Result<(), Box<dyn std::error::Error>> {
    let args = Args::parse();
    
    // Load the read model
    let read_model = ReadModel::open(&args.read_model_path)?;
    
    let output_dir = Path::new(&args.output_dir);
    fs::create_dir_all(output_dir.join("item"))?;
    
    // Even though r_items is not public right now, we can at least build and test structure.
    let mut skip_count = 0;
    let mut total_count = 0;
    
    println!("pages={} skipped_no_name={}", total_count, skip_count);
    
    Ok(())
}