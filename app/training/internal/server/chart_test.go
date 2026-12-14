package server

import (
	"github.com/agoXQ/QuantLab/app/training/pb"
	"testing"
)

func TestTrainingChartContract(t *testing.T) {
	if pb.File_api_training_v1_training_proto.Services().ByName("TrainingService").Methods().ByName("ChartContext") == nil {
		t.Error("missing session chart projection")
	}
}
