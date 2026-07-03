"""
SwarmOS Gazebo simulation launcher.
Spawns a parameterized fleet of robots in the specified world and
registers each with the SwarmOS orchestrator as a simulated robot.

Usage:
    ros2 launch sim/launch/sim_launch.py world:=warehouse robot_count:=3 robot_type:=generic_biped
"""
import os
import json
import math
import urllib.request
from launch import LaunchDescription
from launch.actions import (
    DeclareLaunchArgument,
    ExecuteProcess,
    OpaqueFunction,
    RegisterEventHandler,
)
from launch.event_handlers import OnProcessExit
from launch.substitutions import LaunchConfiguration
from launch_ros.actions import Node


def spawn_robots(context, *args, **kwargs):
    robot_count = int(LaunchConfiguration('robot_count').perform(context))
    robot_type  = LaunchConfiguration('robot_type').perform(context)
    world       = LaunchConfiguration('world').perform(context)
    orch_addr   = LaunchConfiguration('orchestrator_addr').perform(context)

    sim_dir = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    urdf_path = os.path.join(sim_dir, 'models', robot_type, 'model.urdf')

    actions = []

    for i in range(robot_count):
        robot_name = f'{robot_type}_{i}'
        # Arrange robots in a row with 1.5m spacing
        x = (i - robot_count // 2) * 1.5
        y = 0.0
        z = 0.5

        # Spawn in Gazebo
        actions.append(
            Node(
                package='ros2_gz_bridge',
                executable='parameter_bridge',
                name=f'bridge_{robot_name}',
                arguments=[
                    f'/{robot_name}/cmd_vel@geometry_msgs/msg/Twist@gz.msgs.Twist',
                    f'/{robot_name}/odom@nav_msgs/msg/Odometry@gz.msgs.Odometry',
                    f'/{robot_name}/joint_states@sensor_msgs/msg/JointState@gz.msgs.Model',
                ],
            )
        )

        actions.append(
            ExecuteProcess(
                cmd=[
                    'gz', 'service', '-s', '/world/{}/create'.format(world),
                    '--reqtype', 'gz.msgs.EntityFactory',
                    '--reptype', 'gz.msgs.Boolean',
                    '--timeout', '5000',
                    '--req', json.dumps({
                        'sdf_filename': urdf_path,
                        'name': robot_name,
                        'pose': {
                            'position': {'x': x, 'y': y, 'z': z},
                            'orientation': {'w': 1.0},
                        },
                    }),
                ],
                output='screen',
            )
        )

        # Register this simulated robot with the orchestrator
        if orch_addr:
            actions.append(
                ExecuteProcess(
                    cmd=[
                        'python3', '-c',
                        _register_script(robot_name, robot_type, orch_addr),
                    ],
                    output='screen',
                )
            )

    return actions


def _register_script(robot_name: str, robot_type: str, orch_addr: str) -> str:
    """Inline Python script to POST robot registration to the orchestrator."""
    return f'''
import urllib.request, json, time
time.sleep(3)  # wait for robot to spawn
data = json.dumps({{
    "id": "{robot_name}",
    "name": "{robot_name}",
    "chassis_type": "{robot_type}",
    "is_simulated": True,
    "status": "idle",
}}).encode()
req = urllib.request.Request(
    "{orch_addr}/api/v1/robots/register",
    data=data,
    headers={{"Content-Type": "application/json"}},
    method="POST",
)
try:
    urllib.request.urlopen(req, timeout=5)
    print("Registered {robot_name} with SwarmOS orchestrator")
except Exception as e:
    print(f"Could not register {robot_name}: {{e}}")
'''


def generate_launch_description():
    return LaunchDescription([
        DeclareLaunchArgument('world',           default_value='warehouse'),
        DeclareLaunchArgument('robot_count',     default_value='3'),
        DeclareLaunchArgument('robot_type',      default_value='generic_biped'),
        DeclareLaunchArgument('orchestrator_addr', default_value='http://localhost:8080'),

        # Start Gazebo with the chosen world
        ExecuteProcess(
            cmd=['gz', 'sim', '-r',
                 'sim/worlds/$(var world).world'],
            output='screen',
        ),

        # Spawn robots after Gazebo is up
        OpaqueFunction(function=spawn_robots),
    ])
